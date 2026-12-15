package main

import (
	"encoding/hex"
	"testing"
	"time"

	"fairrate/blockchain/internal/blockchain"
	"fairrate/blockchain/internal/crypto"
	"fairrate/blockchain/pkg/types"
)

// newTestNode creates a validatorNode with empty state for transfer tests.
func newTestNode(t *testing.T) *validatorNode {
	t.Helper()
	return &validatorNode{
		id:         "test-validator",
		state:      blockchain.NewState(),
		chain:      blockchain.NewChain(testGenesis()),
		validators: make(map[string]*crypto.PublicKey),
		pool:       blockchain.NewTxPool(),
	}
}

func testGenesis() *blockchain.Block {
	g := &blockchain.Block{
		Index:        0,
		Timestamp:    time.Now().Unix(),
		Transactions: []types.Transaction{},
		PrevHash:     hex.EncodeToString(make([]byte, 32)),
		Validator:    "genesis",
	}
	g.Hash = g.ComputeHash()
	g.MerkleRoot = g.ComputeMerkleRoot()
	return g
}

// setupInvestors registers a property and two investors with keys and balances.
func setupInvestors(t *testing.T, node *validatorNode) (string, string, *crypto.PrivateKey, *crypto.PrivateKey) {
	t.Helper()
	prop := &types.Property{
		ID:               "prop-1",
		Name:             "Test Property",
		Address:          "123 Main St",
		AuthorizedSupply: 1000,
		IssuedSupply:     100,
		Active:           true,
		CreatedAt:        time.Now().Unix(),
		Owner:            "admin-1",
	}
	node.state.RegisterProperty(prop)
	node.state.SetBalance("prop-1", "inv-a", 100)
	node.state.SetBalance("prop-1", "inv-b", 0)

	privA, pubA, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	privB, pubB, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	node.state.SetInvestorKey("inv-a", pubA.Bytes())
	node.state.SetInvestorKey("inv-b", pubB.Bytes())

	return "inv-a", "inv-b", privA, privB
}

func signTransfer(t *testing.T, tx *types.Transaction, priv *crypto.PrivateKey) {
	t.Helper()
	sig, err := priv.Sign([]byte(tx.Hash()))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	tx.Signature = sig
}

func TestApplyTransferValid(t *testing.T) {
	node := newTestNode(t)
	sender, recipient, privA, _ := setupInvestors(t, node)

	tx := types.Transaction{
		ID:          "tx-valid",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       0,
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx, privA)

	updates := []types.Balance{}
	if err := node.applyTransfer(tx, &updates); err != nil {
		t.Fatalf("valid transfer failed: %v", err)
	}

	if node.state.GetBalance("prop-1", sender) != 70 {
		t.Errorf("sender balance = %d, want 70", node.state.GetBalance("prop-1", sender))
	}
	if node.state.GetBalance("prop-1", recipient) != 30 {
		t.Errorf("recipient balance = %d, want 30", node.state.GetBalance("prop-1", recipient))
	}
	if node.state.GetNonce(sender) != 1 {
		t.Errorf("sender nonce = %d, want 1", node.state.GetNonce(sender))
	}
	if len(updates) != 2 {
		t.Errorf("expected 2 balance updates, got %d", len(updates))
	}
}

func TestApplyTransferInsufficientBalance(t *testing.T) {
	node := newTestNode(t)
	sender, recipient, privA, _ := setupInvestors(t, node)

	tx := types.Transaction{
		ID:          "tx-insuff",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    200, // sender only has 100
		Nonce:       0,
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx, privA)

	updates := []types.Balance{}
	if err := node.applyTransfer(tx, &updates); err == nil {
		t.Fatal("expected insufficient balance error")
	} else {
		t.Logf("correctly rejected: %v", err)
	}
	// Balances unchanged.
	if node.state.GetBalance("prop-1", sender) != 100 {
		t.Errorf("sender balance changed to %d", node.state.GetBalance("prop-1", sender))
	}
}

func TestApplyTransferInvalidSignature(t *testing.T) {
	node := newTestNode(t)
	sender, recipient, _, _ := setupInvestors(t, node)

	tx := types.Transaction{
		ID:          "tx-badsig",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       0,
		Timestamp:   time.Now().Unix(),
		Signature:   []byte("not-a-valid-signature"),
	}

	updates := []types.Balance{}
	if err := node.applyTransfer(tx, &updates); err == nil {
		t.Fatal("expected invalid signature error")
	}
}

func TestApplyTransferWrongNonce(t *testing.T) {
	node := newTestNode(t)
	sender, recipient, privA, _ := setupInvestors(t, node)

	tx := types.Transaction{
		ID:          "tx-nonce",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       5, // expected nonce is 0
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx, privA)

	updates := []types.Balance{}
	if err := node.applyTransfer(tx, &updates); err == nil {
		t.Fatal("expected nonce mismatch error")
	}
}

func TestApplyTransferUnknownProperty(t *testing.T) {
	node := newTestNode(t)
	sender, recipient, privA, _ := setupInvestors(t, node)

	tx := types.Transaction{
		ID:          "tx-noprop",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-unknown",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       0,
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx, privA)

	updates := []types.Balance{}
	if err := node.applyTransfer(tx, &updates); err == nil {
		t.Fatal("expected unknown property error")
	}
}

func TestApplyTransferInactiveProperty(t *testing.T) {
	node := newTestNode(t)
	sender, recipient, privA, _ := setupInvestors(t, node)

	// Deactivate the property.
	prop, _ := node.state.GetProperty("prop-1")
	prop.Active = false
	node.state.RegisterProperty(prop)

	tx := types.Transaction{
		ID:          "tx-inactive",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       0,
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx, privA)

	updates := []types.Balance{}
	if err := node.applyTransfer(tx, &updates); err == nil {
		t.Fatal("expected inactive property error")
	}
}

func TestApplyTransferUnknownSenderKey(t *testing.T) {
	node := newTestNode(t)
	_, recipient, _, _ := setupInvestors(t, node)

	// Sender has no registered public key.
	otherPriv, _, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	tx := types.Transaction{
		ID:          "tx-nokey",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      "inv-unknown",
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       0,
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx, otherPriv)

	updates := []types.Balance{}
	if err := node.applyTransfer(tx, &updates); err == nil {
		t.Fatal("expected unknown sender key error")
	}
}

func TestApplyTransferDoubleSpendNonce(t *testing.T) {
	node := newTestNode(t)
	sender, recipient, privA, _ := setupInvestors(t, node)

	// First transfer with nonce 0 succeeds.
	tx1 := types.Transaction{
		ID:          "tx-nonce-1",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       0,
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx1, privA)
	if err := node.applyTransfer(tx1, &[]types.Balance{}); err != nil {
		t.Fatalf("first transfer failed: %v", err)
	}

	// Replay the same nonce 0 - should fail because nonce is now 1.
	tx2 := types.Transaction{
		ID:          "tx-nonce-2",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       0, // replayed
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx2, privA)

	if err := node.applyTransfer(tx2, &[]types.Balance{}); err == nil {
		t.Fatal("expected replayed nonce to be rejected")
	}

	// Correct next nonce (1) should succeed.
	tx3 := types.Transaction{
		ID:          "tx-nonce-3",
		Type:        types.TxTypeTransfer,
		PropertyID:  "prop-1",
		Sender:      sender,
		Recipient:   recipient,
		Quantity:    30,
		Nonce:       1,
		Timestamp:   time.Now().Unix(),
	}
	signTransfer(t, &tx3, privA)
	if err := node.applyTransfer(tx3, &[]types.Balance{}); err != nil {
		t.Fatalf("second transfer with nonce 1 failed: %v", err)
	}
	if node.state.GetBalance("prop-1", sender) != 40 {
		t.Errorf("sender balance = %d, want 40", node.state.GetBalance("prop-1", sender))
	}
	if node.state.GetBalance("prop-1", recipient) != 60 {
		t.Errorf("recipient balance = %d, want 60", node.state.GetBalance("prop-1", recipient))
	}
}
