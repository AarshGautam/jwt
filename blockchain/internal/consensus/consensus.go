package consensus

import (
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"

	"fairrate/blockchain/internal/blockchain"
)

// MessageType labels a PBFT-inspired consensus message.
type MessageType string

const (
	MsgProposal   MessageType = "PROPOSAL"
	MsgPrepare    MessageType = "PREPARE"
	MsgCommit     MessageType = "COMMIT"
	MsgViewChange MessageType = "VIEWCHANGE"
)

// Message is a signed consensus message exchanged between validators.
type Message struct {
	Type      MessageType `json:"type"`
	View      int64       `json:"view"`
	Round     int64       `json:"round"`
	Block     *blockchain.Block `json:"block,omitempty"`
	BlockHash string      `json:"block_hash"`
	Sender    string      `json:"sender"`   // validator pubkey hex
	Signature []byte      `json:"signature"`
}

// Config holds a validator's identity and the validator set.
type Config struct {
	ValidatorID  string            // this node's pubkey hex
	PrivateKey   []byte            // hex-encoded ed25519 private key
	Validators   map[string][]byte // validator pubkey hex -> ed25519 pubkey bytes
	Quorum       int               // votes required to proceed (2f+1)
}

// Engine is the PBFT-inspired consensus state machine for one validator.
type Engine struct {
	mu   sync.Mutex
	cfg  Config
	view int64
	round int64
	leader string

	proposed        *blockchain.Block          // block this node proposed in current view/round
	proposalByHash  map[string]*blockchain.Block // received proposals keyed by hash
	prepares        map[string]map[string]*Message // view|round|hash -> sender -> prepare
	commits         map[string]map[string]*Message // view|round|hash -> sender -> commit
	finalised       map[string]bool            // block hash -> already finalised

	onBlock   func(*blockchain.Block) // callback when a block is committed
	onPropose func()                  // callback when it is this node's turn to propose
}

// NewEngine creates a consensus engine for a validator.
func NewEngine(cfg Config) *Engine {
	ids := sortedValidatorIDs(cfg.Validators)
	leader := ""
	if len(ids) > 0 {
		leader = ids[0]
	}
	return &Engine{
		cfg:            cfg,
		view:           0,
		round:          0,
		leader:         leader,
		prepares:       make(map[string]map[string]*Message),
		commits:        make(map[string]map[string]*Message),
		finalised:      make(map[string]bool),
		proposalByHash: make(map[string]*blockchain.Block),
	}
}

func sortedValidatorIDs(vals map[string][]byte) []string {
	ids := make([]string, 0, len(vals))
	for id := range vals {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// SetCallbacks hooks block-commit and proposal-trigger handlers.
func (e *Engine) SetCallbacks(onBlock func(*blockchain.Block), onPropose func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.onBlock = onBlock
	e.onPropose = onPropose
}

// IsLeader reports whether this validator is the current leader.
func (e *Engine) IsLeader() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.leader == e.cfg.ValidatorID
}

// CurrentView returns the current view number.
func (e *Engine) CurrentView() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.view
}

// Propose assembles a block from pending transactions and broadcasts a PROPOSAL.
// Called only by the leader. The lock is not held during network broadcast.
func (e *Engine) Propose(block *blockchain.Block) {
	e.mu.Lock()
	if e.leader != e.cfg.ValidatorID {
		e.mu.Unlock()
		log.Printf("[consensus] not leader, ignoring propose")
		return
	}
	block.View = e.view
	block.Round = e.round
	block.Validator = e.cfg.ValidatorID
	block.Hash = block.ComputeHash()
	block.MerkleRoot = block.ComputeMerkleRoot()

	// Block integrity signature.
	blockSig, err := ed25519Sign(e.cfg.PrivateKey, block.SignHash())
	if err != nil {
		e.mu.Unlock()
		log.Printf("[consensus] sign block failed: %v", err)
		return
	}
	block.Signature = blockSig

	e.proposed = block
	e.proposalByHash[block.Hash] = block

	msg := &Message{
		Type:      MsgProposal,
		View:      e.view,
		Round:     e.round,
		Block:     block,
		BlockHash: block.Hash,
		Sender:    e.cfg.ValidatorID,
	}
	msgSig, err := ed25519Sign(e.cfg.PrivateKey, msgBytes(msg))
	if err != nil {
		e.mu.Unlock()
		log.Printf("[consensus] sign message failed: %v", err)
		return
	}
	msg.Signature = msgSig
	e.mu.Unlock()

	e.broadcast(msg)
}

// HandleProposal processes an incoming PROPOSAL message.
func (e *Engine) HandleProposal(msg *Message) error {
	e.mu.Lock()
	block := msg.Block
	if block == nil {
		e.mu.Unlock()
		return errors.New("proposal has no block")
	}
	if msg.View != e.view || msg.Round != e.round {
		e.mu.Unlock()
		return errors.New("proposal view/round mismatch")
	}
	if !verifySignature(msg) {
		e.mu.Unlock()
		return errors.New("invalid proposal signature")
	}
	tip := ""
	if blockchain.ChainTipHash != nil {
		tip = blockchain.ChainTipHash()
	}
	if err := block.ValidateHeader(tip, block.Index); err != nil {
		e.mu.Unlock()
		return fmt.Errorf("invalid block header: %w", err)
	}

	e.proposalByHash[block.Hash] = block
	e.prepares[prepareKey(msg.View, msg.Round, block.Hash)] = make(map[string]*Message)

	prepare := &Message{
		Type:      MsgPrepare,
		View:      msg.View,
		Round:     msg.Round,
		BlockHash: block.Hash,
		Sender:    e.cfg.ValidatorID,
	}
	prepare.Signature, _ = ed25519Sign(e.cfg.PrivateKey, msgBytes(prepare))
	e.mu.Unlock()

	// Broadcast prepare outside the lock to avoid deadlock with peer handlers.
	e.broadcast(prepare)
	return nil
}

// HandlePrepare processes an incoming PREPARE message.
func (e *Engine) HandlePrepare(msg *Message) error {
	e.mu.Lock()
	key := prepareKey(msg.View, msg.Round, msg.BlockHash)
	if e.prepares[key] == nil {
		e.prepares[key] = make(map[string]*Message)
	}
	if _, dup := e.prepares[key][msg.Sender]; dup {
		e.mu.Unlock()
		return nil // duplicate prepare from same sender
	}
	if !verifySignature(msg) {
		e.mu.Unlock()
		return errors.New("invalid prepare signature")
	}
	e.prepares[key][msg.Sender] = msg

	quorumReached := len(e.prepares[key]) >= e.cfg.Quorum
	e.mu.Unlock()

	if quorumReached {
		commit := &Message{
			Type:      MsgCommit,
			View:      msg.View,
			Round:     msg.Round,
			BlockHash: msg.BlockHash,
			Sender:    e.cfg.ValidatorID,
		}
		commit.Signature, _ = ed25519Sign(e.cfg.PrivateKey, msgBytes(commit))
		e.broadcast(commit)
	}
	return nil
}

// HandleCommit processes an incoming COMMIT message.
// Returns the block to finalise once a commit quorum is reached.
func (e *Engine) HandleCommit(msg *Message) (*blockchain.Block, error) {
	e.mu.Lock()
	key := commitKey(msg.View, msg.Round, msg.BlockHash)
	if e.commits[key] == nil {
		e.commits[key] = make(map[string]*Message)
	}
	if _, dup := e.commits[key][msg.Sender]; dup {
		e.mu.Unlock()
		return nil, nil
	}
	if !verifySignature(msg) {
		e.mu.Unlock()
		return nil, errors.New("invalid commit signature")
	}
	e.commits[key][msg.Sender] = msg

	shouldFinalise := len(e.commits[key]) >= e.cfg.Quorum && !e.finalised[msg.BlockHash]
	if shouldFinalise {
		e.finalised[msg.BlockHash] = true
	}
	e.mu.Unlock()

	if !shouldFinalise {
		return nil, nil
	}

	block := e.proposalByHash[msg.BlockHash]
	if block == nil {
		e.mu.Lock()
		block = e.proposed
		e.mu.Unlock()
	}
	e.advanceViewNoLock()
	return block, nil
}

// HandleViewChange processes a VIEWCHANGE message (leader failure recovery).
func (e *Engine) HandleViewChange(msg *Message) error {
	e.mu.Lock()
	if msg.View <= e.view {
		e.mu.Unlock()
		return nil // ignore stale view changes
	}
	e.doViewChangeLocked(msg.View)
	e.mu.Unlock()
	return nil
}

// TriggerViewChange starts a view change (e.g. on leader timeout).
func (e *Engine) TriggerViewChange() {
	e.mu.Lock()
	e.doViewChangeLocked(e.view + 1)
	e.mu.Unlock()
}

func (e *Engine) doViewChangeLocked(newView int64) {
	e.view = newView
	e.round = 0
	ids := sortedValidatorIDs(e.cfg.Validators)
	e.leader = ids[int(e.view)%len(ids)]
	e.prepares = make(map[string]map[string]*Message)
	e.commits = make(map[string]map[string]*Message)
	log.Printf("[consensus] view change to %d, leader %s", e.view, e.leader)
}

func (e *Engine) advanceViewNoLock() {
	e.mu.Lock()
	e.round++
	if e.round > 3 { // cap rounds per view before view change
		e.doViewChangeLocked(e.view + 1)
	}
	e.mu.Unlock()
}

// ProposedBlock returns the block this validator has proposed (or nil).
func (e *Engine) ProposedBlock() *blockchain.Block {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.proposed
}

func prepareKey(view, round int64, hash string) string {
	return fmt.Sprintf("prepare|%d|%d|%s", view, round, hash)
}

func commitKey(view, round int64, hash string) string {
	return fmt.Sprintf("commit|%d|%d|%s", view, round, hash)
}

func (e *Engine) broadcast(msg *Message) {
	// Delivered by the network layer to peer validators. Fired in a goroutine so
	// the consensus lock is never held during network I/O, preventing deadlock
	// with peer message handlers that also acquire the lock.
	if broadcastHook != nil {
		go broadcastHook(msg)
	}
}

// broadcastHook is set by the validator node to fan messages to peers.
var broadcastHook func(*Message)

// SetBroadcastHook wires the engine to the network transport.
func SetBroadcastHook(hook func(*Message)) {
	broadcastHook = hook
}

var _ = errors.New
