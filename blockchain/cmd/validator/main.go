package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"sort"
	"time"

	"fairrate/blockchain/internal/api"
	"fairrate/blockchain/internal/blockchain"
	"fairrate/blockchain/internal/consensus"
	"fairrate/blockchain/internal/crypto"
	"fairrate/blockchain/internal/distribution"
	"fairrate/blockchain/internal/network"
	"fairrate/blockchain/internal/storage"
	"fairrate/blockchain/pkg/types"
)

// validatorNode wires state, chain, consensus, network and persistence together.
type validatorNode struct {
	id        string
	addr      string
	privKey   *crypto.PrivateKey
	pubKey    *crypto.PublicKey
	validators map[string]*crypto.PublicKey // id -> pubkey
	peers     map[string]*network.Peer

	chain   *blockchain.Chain
	state   *blockchain.State
	pool    *blockchain.TxPool
	engine  *consensus.Engine
	server  *network.Server
	store   *storage.DB
}

func main() {
	id := flag.String("id", "", "validator id (pubkey hex)")
	addr := flag.String("addr", "", "this node's listen address, e.g. 127.0.0.1:7001")
	peers := flag.String("peers", "", "comma-separated peer addresses")
	dbPath := flag.String("db", "ledger.sqlite", "sqlite database path")
	apiAddr := flag.String("api-addr", "", "HTTP API listen address, e.g. 127.0.0.1:8001")
	flag.Parse()

	if *id == "" || *addr == "" {
		log.Fatal("--id and --addr are required")
	}

	// Load or generate this validator's key. In production the key is provisioned
	// out of band; here we derive a deterministic key from the id for testing.
	priv, pub := deterministicKey(*id)

	// Bootstrap the validator set from the known addresses. For the reference
	// four-validator network, start four processes with ids v1..v4 and matching
	// addresses.
	validatorAddrs := parsePeers(*peers, *addr)
	validators := make(map[string]*crypto.PublicKey)
	for vid := range validatorAddrs {
		vpub := deterministicPubKey(vid)
		validators[vid] = vpub
	}

	store, err := storage.Open(*dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}

	// Recover state from committed blocks (node recovery).
	blocks, err := store.LoadBlocks()
	if err != nil {
		log.Fatalf("load blocks: %v", err)
	}
	chain, state, err := replayChain(blocks)
	if err != nil {
		log.Fatalf("replay chain: %v", err)
	}

	// Load persisted properties and balances into state.
	props, err := store.LoadProperties()
	if err != nil {
		log.Fatalf("load properties: %v", err)
	}
	for _, p := range props {
		state.RegisterProperty(p)
	}
	balances, err := store.LoadBalances()
	if err != nil {
		log.Fatalf("load balances: %v", err)
	}
	for _, b := range balances {
		state.SetBalance(b.PropertyID, b.InvestorID, b.Shares)
	}

	pool := blockchain.NewTxPool()

	// Wire consensus.
	cfg := consensus.Config{
		ValidatorID: *id,
		PrivateKey:  []byte(hex.EncodeToString(priv.Bytes())),
		Validators:  pubKeysToBytes(validators),
		Quorum:      quorum(len(validators)),
	}
	engine := consensus.NewEngine(cfg)
	consensus.SetValidators(pubKeysToBytes(validators))

	node := &validatorNode{
		id:         *id,
		addr:       *addr,
		privKey:    priv,
		pubKey:     pub,
		validators: validators,
		peers:      make(map[string]*network.Peer),
		chain:      chain,
		state:      state,
		pool:       pool,
		engine:     engine,
		store:      store,
	}

	// Peer clients.
	for vid, vaddr := range validatorAddrs {
		if vid == *id {
			continue
		}
		node.peers[vid] = network.NewPeer(vaddr)
	}

	// Consensus callbacks.
	engine.SetCallbacks(
		func(block *blockchain.Block) { node.commitBlock(block) },
		func() { node.maybePropose() },
	)

	// Broadcast hook: fan consensus messages to peers.
	consensus.SetBroadcastHook(func(msg *consensus.Message) {
		for _, peer := range node.peers {
			if err := peer.Send(msg); err != nil {
				log.Printf("[network] send to peer failed: %v", err)
			}
		}
	})

	// Incoming message handler for the HTTP server.
	handler := network.MessageHandler(func(msg *consensus.Message) error {
		switch msg.Type {
		case consensus.MsgProposal:
			return engine.HandleProposal(msg)
		case consensus.MsgPrepare:
			return engine.HandlePrepare(msg)
		case consensus.MsgCommit:
			block, err := engine.HandleCommit(msg)
			if err != nil {
				return err
			}
			if block != nil {
				node.commitBlock(block)
			}
			return nil
		case consensus.MsgViewChange:
			return engine.HandleViewChange(msg)
		}
		return nil
	})
	node.server = network.NewServer(*addr, handler)

	// Wire chain-tip resolver for header validation.
	blockchain.ChainTipHash = func() string {
		return node.chain.TopHash()
	}

	if err := node.server.Start(); err != nil {
		log.Fatalf("server: %v", err)
	}

	// HTTP API for clients (investors, administrators, property managers).
	if *apiAddr != "" {
		apiServer := api.NewServer(node)
		go func() {
			if err := apiServer.ListenAndServe(*apiAddr); err != nil {
				log.Printf("api server: %v", err)
			}
		}()
	}

	// Block until the process is interrupted.
	select {}
}

// commitBlock finalises a committed block: applies state, persists, clears pool.
func (n *validatorNode) commitBlock(block *blockchain.Block) {
	log.Printf("[commit] block %d hash %s txs=%d", block.Index, block.Hash[:12], len(block.Transactions))

	var balanceUpdates []types.Balance
	for _, tx := range block.Transactions {
		if err := n.applyTransaction(tx, &balanceUpdates); err != nil {
			log.Printf("[commit] skipping invalid tx %s: %v", tx.ID, err)
			continue
		}
	}
	if err := n.store.SaveBlock(block); err != nil {
		log.Printf("[commit] store block: %v", err)
	}
	if len(balanceUpdates) > 0 {
		if err := n.store.SaveBalances(balanceUpdates); err != nil {
			log.Printf("[commit] store balances: %v", err)
		}
	}
	var ids []string
	for _, tx := range block.Transactions {
		ids = append(ids, tx.ID)
	}
	n.pool.Clear(ids)
	n.chain.Append(block)

	// If we are the new leader, propose the next block after a short delay.
	go func() {
		time.Sleep(500 * time.Millisecond)
		n.maybePropose()
	}()
}

// applyTransaction validates and applies a single transaction to state.
func (n *validatorNode) applyTransaction(tx types.Transaction, updates *[]types.Balance) error {
	switch tx.Type {
	case types.TxTypeIssuance:
		return n.applyIssuance(tx, updates)
	case types.TxTypeTransfer:
		return n.applyTransfer(tx, updates)
	case types.TxTypeDistribution:
		return n.applyDistribution(tx, updates)
	default:
		return fmt.Errorf("unknown transaction type %s", tx.Type)
	}
}

func (n *validatorNode) applyIssuance(tx types.Transaction, updates *[]types.Balance) error {
	p, ok := n.state.GetProperty(tx.PropertyID)
	if !ok {
		return fmt.Errorf("property %s not registered", tx.PropertyID)
	}
	if !p.Active {
		return fmt.Errorf("property %s inactive", tx.PropertyID)
	}
	issued := n.state.GetIssuedSupply(tx.PropertyID)
	if issued+tx.Quantity > p.AuthorizedSupply {
		return fmt.Errorf("issuance exceeds authorised supply: %d+%d > %d", issued, tx.Quantity, p.AuthorizedSupply)
	}
	n.state.AddShares(tx.PropertyID, tx.Recipient, tx.Quantity)
	n.state.UpdateIssuedSupply(tx.PropertyID, tx.Quantity)
	*updates = append(*updates, types.Balance{PropertyID: tx.PropertyID, InvestorID: tx.Recipient, Shares: n.state.GetBalance(tx.PropertyID, tx.Recipient)})
	return nil
}

func (n *validatorNode) applyTransfer(tx types.Transaction, updates *[]types.Balance) error {
	p, ok := n.state.GetProperty(tx.PropertyID)
	if !ok {
		return fmt.Errorf("property %s not registered", tx.PropertyID)
	}
	if !p.Active {
		return fmt.Errorf("property %s inactive", tx.PropertyID)
	}
	// Signature verification against the investor's registered public key.
	pubKeyBytes, ok := n.state.GetInvestorKey(tx.Sender)
	if !ok {
		return fmt.Errorf("sender %s has no registered public key", tx.Sender)
	}
	pub, err := crypto.PublicKeyFromHex(hex.EncodeToString(pubKeyBytes))
	if err != nil {
		return fmt.Errorf("invalid public key for sender %s", tx.Sender)
	}
	if !pub.Verify([]byte(tx.Hash()), tx.Signature) {
		return fmt.Errorf("invalid signature on transfer %s", tx.ID)
	}
	// Nonce replay protection.
	expected := n.state.GetNonce(tx.Sender)
	if tx.Nonce != expected {
		return fmt.Errorf("nonce mismatch: %d != %d", tx.Nonce, expected)
	}
	// Balance check.
	if n.state.GetBalance(tx.PropertyID, tx.Sender) < tx.Quantity {
		return fmt.Errorf("insufficient balance for %s", tx.Sender)
	}
	if err := n.state.SubShares(tx.PropertyID, tx.Sender, tx.Quantity); err != nil {
		return err
	}
	n.state.AddShares(tx.PropertyID, tx.Recipient, tx.Quantity)
	n.state.IncrementNonce(tx.Sender)
	*updates = append(*updates,
		types.Balance{PropertyID: tx.PropertyID, InvestorID: tx.Sender, Shares: n.state.GetBalance(tx.PropertyID, tx.Sender)},
		types.Balance{PropertyID: tx.PropertyID, InvestorID: tx.Recipient, Shares: n.state.GetBalance(tx.PropertyID, tx.Recipient)},
	)
	return nil
}

func (n *validatorNode) applyDistribution(tx types.Transaction, updates *[]types.Balance) error {
	// Distributions are recorded on-chain as computed allocations; state is
	// informational (balances unchanged). Validate the rental period references
	// a registered property.
	if _, ok := n.state.GetProperty(tx.PropertyID); !ok {
		return fmt.Errorf("property %s not registered", tx.PropertyID)
	}
	return nil
}

// maybePropose creates a block from the pool if this node is the leader.
func (n *validatorNode) maybePropose() {
	if !n.engine.IsLeader() {
		return
	}
	txs := n.pool.Pending(100)
	if len(txs) == 0 {
		return
	}
	prev := n.chain.Tip()
	block := &blockchain.Block{
		Index:        prev.Index + 1,
		Timestamp:    time.Now().Unix(),
		Transactions: txs,
		PrevHash:     prev.Hash,
	}
	n.engine.Propose(block)
}

// Replay committed blocks into an empty chain and state (recovery).
func replayChain(blocks []*blockchain.Block) (*blockchain.Chain, *blockchain.State, error) {
	if len(blocks) == 0 {
		genesis := &blockchain.Block{
			Index:        0,
			Timestamp:    time.Now().Unix(),
			Transactions: []types.Transaction{},
			PrevHash:     hex.EncodeToString(make([]byte, 32)),
			Validator:    "genesis",
		}
		genesis.Hash = genesis.ComputeHash()
		genesis.MerkleRoot = genesis.ComputeMerkleRoot()
		return blockchain.NewChain(genesis), blockchain.NewState(), nil
	}
	genesis := blocks[0]
	chain := blockchain.NewChain(genesis)
	state := blockchain.NewState()
	for _, b := range blocks {
		for _, tx := range b.Transactions {
			// Apply idempotently to reconstruct state.
			_ = applyToState(state, tx)
		}
		if err := chain.Append(b); err != nil {
			return nil, nil, err
		}
	}
	return chain, state, nil
}

func applyToState(s *blockchain.State, tx types.Transaction) error {
	switch tx.Type {
	case types.TxTypeIssuance:
		s.AddShares(tx.PropertyID, tx.Recipient, tx.Quantity)
		s.UpdateIssuedSupply(tx.PropertyID, tx.Quantity)
	case types.TxTypeTransfer:
		s.SubShares(tx.PropertyID, tx.Sender, tx.Quantity)
		s.AddShares(tx.PropertyID, tx.Recipient, tx.Quantity)
		s.IncrementNonce(tx.Sender)
	}
	return nil
}

func (n *validatorNode) distributeRent(period types.RentalPeriod) {
	intervals := n.reconstructIntervals(period.PropertyID, period.StartTime, period.EndTime)
	shareDays, _, err := distribution.ComputeShareDays(period, intervals)
	if err != nil {
		log.Printf("[distribution] share-days: %v", err)
		return
	}
	allocs, err := distribution.Allocate(period, shareDays)
	if err != nil {
		log.Printf("[distribution] allocate: %v", err)
		return
	}
	for _, a := range allocs {
		log.Printf("[distribution] %s: share-days=%.2f amount=%d cents", a.InvestorID, a.ShareDays, a.Amount)
	}
	// Record distribution as an on-chain transaction and propose it.
	total := int64(0)
	for _, a := range allocs {
		total += a.Amount
	}
	if total > 0 {
		payload, _ := encodeAllocations(allocs)
		tx := types.Transaction{
			ID:          hex.EncodeToString(crypto.HashBytes([]byte(period.PropertyID + "|" + fmt.Sprint(period.StartTime)))),
			Type:        types.TxTypeDistribution,
			PropertyID:  period.PropertyID,
			Quantity:    total,
			Timestamp:   period.EndTime,
			Payload:     payload,
		}
		n.pool.Add(&tx)
		n.maybePropose()
	}
}

// reconstructIntervals walks all committed blocks and rebuilds per-investor
// ownership intervals for a property within [start, end). Each issuance or
// transfer timestamps a state change; intervals are closed at each change and
// clamped to the rental period. Half-open [start, end).
func (n *validatorNode) reconstructIntervals(propertyID string, start, end int64) []types.OwnershipInterval {
	blocks := n.chain.Slice(0, n.chain.Height()+1)

	type change struct {
		ts       int64
		investor string
		delta    int64 // positive = shares gained, negative = shares lost
	}

	var changes []change
	for _, b := range blocks {
		for _, tx := range b.Transactions {
			if tx.PropertyID != propertyID {
				continue
			}
			switch tx.Type {
			case types.TxTypeIssuance:
				changes = append(changes, change{ts: tx.Timestamp, investor: tx.Recipient, delta: tx.Quantity})
			case types.TxTypeTransfer:
				changes = append(changes, change{ts: tx.Timestamp, investor: tx.Sender, delta: -tx.Quantity})
				changes = append(changes, change{ts: tx.Timestamp, investor: tx.Recipient, delta: tx.Quantity})
			}
		}
	}

	// Deterministic ordering: by timestamp, then investor id.
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].ts != changes[j].ts {
			return changes[i].ts < changes[j].ts
		}
		return changes[i].investor < changes[j].investor
	})

	holdings := make(map[string]int64)

	// Apply all changes before the period start to establish the opening state.
	i := 0
	for i < len(changes) && changes[i].ts < start {
		holdings[changes[i].investor] += changes[i].delta
		i++
	}

	intervals := make([]types.OwnershipInterval, 0)
	currentStart := start

	// Walk changes within the period, closing an interval at each change.
	for i < len(changes) && changes[i].ts < end {
		ts := changes[i].ts

		// Close [currentStart, ts) for every current holder.
		if ts > currentStart {
			for investor, shares := range holdings {
				if shares > 0 {
					intervals = append(intervals, types.OwnershipInterval{
						PropertyID: propertyID,
						InvestorID: investor,
						Shares:     shares,
						StartTime:  currentStart,
						EndTime:    ts,
					})
				}
			}
		}

		// Apply every change at this timestamp.
		for i < len(changes) && changes[i].ts == ts {
			holdings[changes[i].investor] += changes[i].delta
			i++
		}
		currentStart = ts
	}

	// Close the final interval up to the period end.
	if end > currentStart {
		for investor, shares := range holdings {
			if shares > 0 {
				intervals = append(intervals, types.OwnershipInterval{
					PropertyID: propertyID,
					InvestorID: investor,
					Shares:     shares,
					StartTime:  currentStart,
					EndTime:    end,
				})
			}
		}
	}

	return intervals
}

// SubmitTransaction validates and pools a client-submitted transaction.
func (n *validatorNode) SubmitTransaction(tx *types.Transaction) error {
	switch tx.Type {
	case types.TxTypeIssuance, types.TxTypeTransfer:
		// Pre-validate before pooling so invalid txs are rejected early.
		updates := []types.Balance{}
		if err := n.applyTransaction(*tx, &updates); err != nil {
			return err
		}
	case types.TxTypeDistribution:
		if _, ok := n.state.GetProperty(tx.PropertyID); !ok {
			return fmt.Errorf("property %s not registered", tx.PropertyID)
		}
	default:
		return fmt.Errorf("unknown transaction type %s", tx.Type)
	}
	if !n.pool.Add(tx) {
		return fmt.Errorf("duplicate transaction id %s", tx.ID)
	}
	if n.engine.IsLeader() {
		n.maybePropose()
	}
	return nil
}

// RegisterProperty registers a property in state and persists it.
func (n *validatorNode) RegisterProperty(p *types.Property) {
	n.state.RegisterProperty(p)
	_ = n.store.SaveProperty(p)
}

// RegisterInvestorKey records an investor's ed25519 public key.
func (n *validatorNode) RegisterInvestorKey(investorID string, pubKey []byte) {
	n.state.SetInvestorKey(investorID, pubKey)
}

// GetProperties returns all registered properties.
func (n *validatorNode) GetProperties() []*types.Property {
	props, err := n.store.LoadProperties()
	if err != nil {
		log.Printf("load properties: %v", err)
		return nil
	}
	return props
}

// GetProperty returns a property by id.
func (n *validatorNode) GetProperty(id string) (*types.Property, bool) {
	return n.state.GetProperty(id)
}

// GetBalance returns an investor's share balance in a property.
func (n *validatorNode) GetBalance(propertyID, investorID string) int64 {
	return n.state.GetBalance(propertyID, investorID)
}

// GetBalances returns all investor balances for a property.
func (n *validatorNode) GetBalances(propertyID string) map[string]int64 {
	return n.state.SnapshotBalances()[propertyID]
}

// GetChainHeight returns the current chain height.
func (n *validatorNode) GetChainHeight() int64 {
	return n.chain.Height()
}

// GetBlocks returns all committed blocks.
func (n *validatorNode) GetBlocks() []*blockchain.Block {
	return n.chain.Slice(0, n.chain.Height()+1)
}

// GetPending returns pooled transactions.
func (n *validatorNode) GetPending() []types.Transaction {
	return n.pool.Pending(1000)
}

// GetStatus returns node status for monitoring.
func (n *validatorNode) GetStatus() map[string]interface{} {
	return map[string]interface{}{
		"node_id":   n.id,
		"addr":      n.addr,
		"height":    n.chain.Height(),
		"view":      n.engine.CurrentView(),
		"is_leader": n.engine.IsLeader(),
		"peers":     len(n.peers),
		"pending":   n.pool.Len(),
	}
}

// DistributeRent computes and proposes a time-weighted rental distribution.
func (n *validatorNode) DistributeRent(period types.RentalPeriod) {
	n.distributeRent(period)
}

func encodeAllocations(allocs []types.Allocation) ([]byte, error) {
	return nil, nil // placeholder: JSON-serialise allocations in a real build
}

func parsePeers(peersCSV, selfAddr string) map[string]string {
	out := make(map[string]string)
	// Expected format: "id1:addr1,id2:addr2,..."
	parts := splitCSV(peersCSV)
	for _, p := range parts {
		kv := splitKV(p)
		if len(kv) == 2 {
			out[kv[0]] = kv[1]
		}
	}
	if selfAddr != "" && out[selfAddr] == "" {
		// If peers list lacks an id for self, register self under its addr.
		out[selfAddr] = selfAddr
	}
	return out
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, p := range split(s, ',') {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func splitKV(s string) []string {
	for i, c := range s {
		if c == ':' {
			return []string{s[:i], s[i+1:]}
		}
	}
	return []string{s}
}

func split(s string, sep rune) []string {
	var out []string
	cur := ""
	for _, c := range s {
		if c == sep {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(c)
		}
	}
	out = append(out, cur)
	return out
}

func deterministicKey(id string) (*crypto.PrivateKey, *crypto.PublicKey) {
	// Deterministic ed25519 seed derived from id (test-only convenience).
	seed := crypto.HashBytes([]byte("fairrate-validator:"+id))
	// ed25519 key from seed: use first 32 bytes as a private key seed.
	priv := ed25519.NewKeyFromSeed(seed[:32])
	pub := priv.Public().(ed25519.PublicKey)
	wPriv, err := crypto.PrivateKeyFromRaw(priv)
	if err != nil {
		log.Fatalf("wrap private key: %v", err)
	}
	wPub, err := crypto.PublicKeyFromRaw(pub)
	if err != nil {
		log.Fatalf("wrap public key: %v", err)
	}
	return wPriv, wPub
}

func deterministicPubKey(id string) *crypto.PublicKey {
	_, pub := deterministicKey(id)
	return pub
}

func pubKeysToBytes(vals map[string]*crypto.PublicKey) map[string][]byte {
	out := make(map[string][]byte, len(vals))
	for k, v := range vals {
		out[k] = v.Bytes()
	}
	return out
}

func quorum(n int) int {
	// PBFT quorum: 2f+1 where f = floor((n-1)/3). For n=4, f=1, quorum=3.
	f := (n - 1) / 3
	return 2*f + 1
}


