package consensus

import (
	"encoding/hex"
	"fmt"
	"sync"
	"testing"
	"time"

	"fairrate/blockchain/internal/blockchain"
	"fairrate/blockchain/internal/crypto"
	"fairrate/blockchain/pkg/types"
)

// testBus collects broadcast messages through a channel for deterministic
// delivery in tests.
type testBus struct {
	mu   sync.Mutex
	msgs []*Message
	ch   chan *Message
}

func newTestBus() *testBus {
	return &testBus{ch: make(chan *Message, 128)}
}

func (b *testBus) collect(msg *Message) {
	b.mu.Lock()
	b.msgs = append(b.msgs, msg)
	b.mu.Unlock()
	// Non-blocking send (channel is buffered).
	select {
	case b.ch <- msg:
	default:
	}
}

func (b *testBus) next(timeout time.Duration) *Message {
	select {
	case msg := <-b.ch:
		return msg
	case <-time.After(timeout):
		return nil
	}
}

func testKeys(t *testing.T, n int) (map[string]*crypto.PrivateKey, map[string][]byte) {
	t.Helper()
	keys := make(map[string]*crypto.PrivateKey)
	pubs := make(map[string][]byte)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("v%d", i)
		priv, pub, err := crypto.GenerateKey()
		if err != nil {
			t.Fatalf("GenerateKey: %v", err)
		}
		keys[id] = priv
		pubs[id] = pub.Bytes()
	}
	return keys, pubs
}

func testBlock(index int64, prevHash, validator string) *blockchain.Block {
	b := &blockchain.Block{
		Index:        index,
		Timestamp:    time.Now().Unix(),
		Transactions: []types.Transaction{},
		PrevHash:     prevHash,
		Validator:    validator,
	}
	b.Hash = b.ComputeHash()
	b.MerkleRoot = b.ComputeMerkleRoot()
	return b
}

func signMessage(t *testing.T, msg *Message, priv *crypto.PrivateKey) {
	t.Helper()
	privKeyBytes := []byte(hex.EncodeToString(priv.Bytes()))
	sig, err := ed25519Sign(privKeyBytes, msgBytes(msg))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	msg.Signature = sig
}

func newEngineForTest(t *testing.T, id string, priv *crypto.PrivateKey, allPubs map[string][]byte, quorum int) *Engine {
	t.Helper()
	return NewEngine(Config{
		ValidatorID: id,
		PrivateKey:  []byte(hex.EncodeToString(priv.Bytes())),
		Validators:  allPubs,
		Quorum:      quorum,
	})
}

// TestConsensusHappyPath exercises the full propose -> prepare -> commit ->
// finalise flow with a quorum of 3 of 4 validators.
func TestConsensusHappyPath(t *testing.T) {
	n := 4
	quorum := 3
	keys, pubs := testKeys(t, n)
	SetValidators(pubs)

	engines := make([]*Engine, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("v%d", i)
		engines[i] = newEngineForTest(t, id, keys[id], pubs, quorum)
	}

	bus := newTestBus()
	SetBroadcastHook(bus.collect)

	prevHash := hex.EncodeToString(make([]byte, 32))
	blockchain.ChainTipHash = func() string { return prevHash }

	// Leader v0 proposes block 1.
	leader := engines[0]
	block := testBlock(1, prevHash, "v0")
	leader.Propose(block)

	prop := bus.next(2 * time.Second)
	if prop == nil {
		t.Fatal("timed out waiting for proposal")
	}
	if prop.Type != MsgProposal || prop.BlockHash != block.Hash {
		t.Fatalf("unexpected proposal: %+v", prop)
	}

	// All engines validate and handle the proposal.
	for _, e := range engines {
		if err := e.HandleProposal(prop); err != nil {
			t.Fatalf("engine %s HandleProposal: %v", e.cfg.ValidatorID, err)
		}
	}

	// Collect the 4 prepares (one per engine).
	var prepares []*Message
	for i := 0; i < n; i++ {
		m := bus.next(2 * time.Second)
		if m == nil {
			t.Fatalf("timed out waiting for prepare %d", i)
		}
		if m.Type != MsgPrepare || m.BlockHash != block.Hash {
			t.Fatalf("unexpected prepare: %+v", m)
		}
		prepares = append(prepares, m)
	}

	// Deliver each prepare to all engines. The 3rd prepare triggers commit
	// broadcasts.
	for _, prepare := range prepares {
		for _, e := range engines {
			if err := e.HandlePrepare(prepare); err != nil {
				t.Fatalf("engine %s HandlePrepare: %v", e.cfg.ValidatorID, err)
			}
		}
	}

	// Collect commits (each engine broadcasts one when it sees quorum prepares).
	var commits []*Message
	for i := 0; i < n; i++ {
		m := bus.next(2 * time.Second)
		if m == nil {
			t.Fatalf("timed out waiting for commit %d", i)
		}
		if m.Type != MsgCommit || m.BlockHash != block.Hash {
			t.Fatalf("unexpected commit: %+v", m)
		}
		commits = append(commits, m)
	}

	// Deliver each commit to all engines. The 3rd commit should finalise the
	// block and return it.
	var finalised *blockchain.Block
	finaliseCount := 0
	for _, commit := range commits {
		for _, e := range engines {
			blk, err := e.HandleCommit(commit)
			if err != nil {
				t.Fatalf("engine %s HandleCommit: %v", e.cfg.ValidatorID, err)
			}
			if blk != nil {
				finalised = blk
				finaliseCount++
			}
		}
	}

	if finaliseCount == 0 {
		t.Fatal("expected at least one engine to finalise the block")
	}
	if finalised == nil || finalised.Hash != block.Hash {
		t.Fatalf("finalised block mismatch: %+v", finalised)
	}
}

// TestConsensusInsufficientQuorum verifies that fewer than quorum prepares
// does not trigger commit broadcasts.
func TestConsensusInsufficientQuorum(t *testing.T) {
	n := 4
	quorum := 3
	keys, pubs := testKeys(t, n)
	SetValidators(pubs)

	engines := make([]*Engine, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("v%d", i)
		engines[i] = newEngineForTest(t, id, keys[id], pubs, quorum)
	}

	bus := newTestBus()
	SetBroadcastHook(bus.collect)

	prevHash := hex.EncodeToString(make([]byte, 32))
	blockchain.ChainTipHash = func() string { return prevHash }

	leader := engines[0]
	block := testBlock(1, prevHash, "v0")
	leader.Propose(block)

	prop := bus.next(2 * time.Second)
	if prop == nil {
		t.Fatal("timed out waiting for proposal")
	}
	for _, e := range engines {
		if err := e.HandleProposal(prop); err != nil {
			t.Fatalf("HandleProposal: %v", err)
		}
	}

	// Only deliver 2 prepares (below quorum of 3) to each engine.
	var prepares []*Message
	for i := 0; i < n; i++ {
		m := bus.next(2 * time.Second)
		if m == nil {
			t.Fatalf("timed out waiting for prepare %d", i)
		}
		prepares = append(prepares, m)
	}
	for i := 0; i < 2; i++ {
		for _, e := range engines {
			if err := e.HandlePrepare(prepares[i]); err != nil {
				t.Fatalf("HandlePrepare: %v", err)
			}
		}
	}

	// No commits should have been broadcast.
	select {
	case m := <-bus.ch:
		t.Fatalf("expected no commits with insufficient quorum, got %+v", m)
	case <-time.After(300 * time.Millisecond):
		// expected: no commits
	}
}

// TestConsensusDuplicatePrepare verifies duplicate prepares from the same
// sender are ignored and do not inflate the quorum count.
func TestConsensusDuplicatePrepare(t *testing.T) {
	n := 4
	quorum := 3
	keys, pubs := testKeys(t, n)
	SetValidators(pubs)

	engines := make([]*Engine, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("v%d", i)
		engines[i] = newEngineForTest(t, id, keys[id], pubs, quorum)
	}

	bus := newTestBus()
	SetBroadcastHook(bus.collect)

	prevHash := hex.EncodeToString(make([]byte, 32))
	blockchain.ChainTipHash = func() string { return prevHash }

	leader := engines[0]
	block := testBlock(1, prevHash, "v0")
	leader.Propose(block)

	prop := bus.next(2 * time.Second)
	if prop == nil {
		t.Fatal("timed out waiting for proposal")
	}
	for _, e := range engines {
		if err := e.HandleProposal(prop); err != nil {
			t.Fatalf("HandleProposal: %v", err)
		}
	}

	var prepares []*Message
	for i := 0; i < n; i++ {
		m := bus.next(2 * time.Second)
		if m == nil {
			t.Fatalf("timed out waiting for prepare %d", i)
		}
		prepares = append(prepares, m)
	}

	// Deliver the first prepare twice to each engine. The duplicate should be
	// ignored, so only 1 unique prepare counts.
	for _, e := range engines {
		if err := e.HandlePrepare(prepares[0]); err != nil {
			t.Fatalf("first HandlePrepare: %v", err)
		}
		if err := e.HandlePrepare(prepares[0]); err != nil {
			t.Fatalf("duplicate HandlePrepare: %v", err)
		}
	}

	// With only 1 unique prepare per engine, no commits should fire.
	select {
	case m := <-bus.ch:
		t.Fatalf("expected no commits with duplicate prepare, got %+v", m)
	case <-time.After(300 * time.Millisecond):
		// expected: no commits
	}
}

// TestConsensusViewChange verifies that TriggerViewChange advances the view
// and elects a new leader, and that HandleViewChange propagates it to peers.
func TestConsensusViewChange(t *testing.T) {
	n := 4
	keys, pubs := testKeys(t, n)
	SetValidators(pubs)

	engines := make([]*Engine, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("v%d", i)
		engines[i] = newEngineForTest(t, id, keys[id], pubs, 3)
	}

	// Initial leader is v0.
	if !engines[0].IsLeader() {
		t.Fatal("expected v0 to be initial leader")
	}
	if engines[0].CurrentView() != 0 {
		t.Fatal("expected initial view 0")
	}

	// Trigger a view change on v0 (changes local state).
	engines[0].TriggerViewChange()
	if engines[0].CurrentView() != 1 {
		t.Fatalf("expected view 1 after TriggerViewChange, got %d", engines[0].CurrentView())
	}
	// Leader of view 1 is v1, so v0 is no longer the leader.
	if engines[0].IsLeader() {
		t.Fatal("expected v0 to NOT be leader after view change to view 1")
	}

	// Construct and sign a view-change message as v0 would broadcast.
	vc := &Message{
		Type:     MsgViewChange,
		View:     1,
		Sender:   "v0",
	}
	privKeyBytes := []byte(hex.EncodeToString(keys["v0"].Bytes()))
	sig, err := ed25519Sign(privKeyBytes, []byte(fmt.Sprintf("VC|%d|%s", 1, "v0")))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	vc.Signature = sig

	// All engines process the view change.
	newLeaderID := ""
	for _, e := range engines {
		if err := e.HandleViewChange(vc); err != nil {
			t.Fatalf("HandleViewChange: %v", err)
		}
		if e.CurrentView() != 1 {
			t.Fatalf("engine %s view should be 1, got %d", e.cfg.ValidatorID, e.CurrentView())
		}
		if e.IsLeader() {
			newLeaderID = e.cfg.ValidatorID
		}
	}

	if newLeaderID == "" {
		t.Fatal("no leader elected after view change")
	}
	// Leader of view 1 is validators[1 % 4] = v1.
	if newLeaderID != "v1" {
		t.Fatalf("expected v1 to be leader of view 1, got %s", newLeaderID)
	}
}

// TestConsensusViewChangeStale verifies that a stale view change (view <= current)
// is ignored.
func TestConsensusViewChangeStale(t *testing.T) {
	n := 4
	keys, pubs := testKeys(t, n)
	SetValidators(pubs)

	engines := make([]*Engine, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("v%d", i)
		engines[i] = newEngineForTest(t, id, keys[id], pubs, 3)
	}

	// Advance to view 1 first.
	engines[0].TriggerViewChange()
	vc := &Message{
		Type:     MsgViewChange,
		View:     1,
		Sender:   "v0",
	}
	privKeyBytes := []byte(hex.EncodeToString(keys["v0"].Bytes()))
	sig, _ := ed25519Sign(privKeyBytes, []byte(fmt.Sprintf("VC|%d|%s", 1, "v0")))
	vc.Signature = sig
	for _, e := range engines {
		if err := e.HandleViewChange(vc); err != nil {
			t.Fatalf("HandleViewChange: %v", err)
		}
	}

	// Now try a stale view change (view 0, already past it).
	staleVC := &Message{
		Type:     MsgViewChange,
		View:     0,
		Sender:   "v0",
	}
	sig, _ = ed25519Sign(privKeyBytes, []byte(fmt.Sprintf("VC|%d|%s", 0, "v0")))
	staleVC.Signature = sig
	for _, e := range engines {
		if err := e.HandleViewChange(staleVC); err != nil {
			t.Fatalf("HandleViewChange: %v", err)
		}
		if e.CurrentView() != 1 {
			t.Fatalf("engine %s view should still be 1, got %d", e.cfg.ValidatorID, e.CurrentView())
		}
	}
}

// TestConsensusNonLeaderCannotPropose verifies that a non-leader engine
// ignores Propose.
func TestConsensusNonLeaderCannotPropose(t *testing.T) {
	n := 4
	keys, pubs := testKeys(t, n)
	SetValidators(pubs)

	engines := make([]*Engine, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("v%d", i)
		engines[i] = newEngineForTest(t, id, keys[id], pubs, 3)
	}

	// v1 is not the leader (leader is v0 in view 0).
	if engines[1].IsLeader() {
		t.Fatal("expected v1 to not be leader")
	}

	prevHash := hex.EncodeToString(make([]byte, 32))
	block := testBlock(1, prevHash, "v1")
	engines[1].Propose(block)

	if engines[1].ProposedBlock() != nil {
		t.Fatal("non-leader should not have a proposed block")
	}
}

// TestConsensusInvalidProposalSignature verifies that a proposal with a bad
// signature is rejected.
func TestConsensusInvalidProposalSignature(t *testing.T) {
	n := 4
	keys, pubs := testKeys(t, n)
	SetValidators(pubs)

	engines := make([]*Engine, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("v%d", i)
		engines[i] = newEngineForTest(t, id, keys[id], pubs, 3)
	}

	bus := newTestBus()
	SetBroadcastHook(bus.collect)

	prevHash := hex.EncodeToString(make([]byte, 32))
	blockchain.ChainTipHash = func() string { return prevHash }

	leader := engines[0]
	block := testBlock(1, prevHash, "v0")
	leader.Propose(block)

	prop := bus.next(2 * time.Second)
	if prop == nil {
		t.Fatal("timed out waiting for proposal")
	}
	// Corrupt the signature.
	prop.Signature = []byte("not-a-real-signature")

	for _, e := range engines {
		if err := e.HandleProposal(prop); err == nil {
			t.Fatalf("engine %s should reject invalid proposal signature", e.cfg.ValidatorID)
		}
	}
}
