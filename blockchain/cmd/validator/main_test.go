package main

import (
	"testing"

	"fairrate/blockchain/internal/blockchain"
	"fairrate/blockchain/internal/distribution"
	"fairrate/blockchain/pkg/types"
)

func testChainWithTx(t *testing.T, txs ...types.Transaction) *blockchain.Chain {
	t.Helper()
	genesis := &blockchain.Block{
		Index:        0,
		Timestamp:    0,
		Transactions: []types.Transaction{},
		PrevHash:     hexEncode32(),
		Validator:    "genesis",
	}
	genesis.Hash = genesis.ComputeHash()
	genesis.MerkleRoot = genesis.ComputeMerkleRoot()

	chain := blockchain.NewChain(genesis)
	for i, tx := range txs {
		block := &blockchain.Block{
			Index:        int64(i + 1),
			Timestamp:    tx.Timestamp,
			Transactions: []types.Transaction{tx},
			PrevHash:     chain.Tip().Hash,
			Validator:    "validator",
		}
		block.Hash = block.ComputeHash()
		block.MerkleRoot = block.ComputeMerkleRoot()
		if err := chain.Append(block); err != nil {
			t.Fatalf("append block %d: %v", i+1, err)
		}
	}
	return chain
}

func hexEncode32() string {
	const enc = "0123456789abcdef"
	b := make([]byte, 32)
	out := make([]byte, 64)
	for i, v := range b {
		out[i*2] = enc[v>>4]
		out[i*2+1] = enc[v&0x0f]
	}
	return string(out)
}

func nodeWithChain(blocks *blockchain.Chain) *validatorNode {
	return &validatorNode{chain: blocks}
}

func TestReconstructIntervalsNoTransfers(t *testing.T) {
	// Investor A issued 100 shares at t=0, holds through the whole period.
	chain := testChainWithTx(t,
		types.Transaction{
			ID:          "tx1",
			Type:        types.TxTypeIssuance,
			PropertyID:  "prop-1",
			Recipient:   "inv-a",
			Quantity:    100,
			Nonce:       0,
			Timestamp:   0,
			Signature:   nil,
		},
	)
	node := nodeWithChain(chain)
	intervals := node.reconstructIntervals("prop-1", 0, 30*86400)
	if len(intervals) != 1 {
		t.Fatalf("expected 1 interval, got %d: %+v", len(intervals), intervals)
	}
	iv := intervals[0]
	if iv.InvestorID != "inv-a" || iv.Shares != 100 || iv.StartTime != 0 || iv.EndTime != 30*86400 {
		t.Fatalf("unexpected interval: %+v", iv)
	}
}

func TestReconstructIntervalsTransferWithinPeriod(t *testing.T) {
	// A issued 100 shares at t=0. Transfers 30 to B at day 10.
	// Period: 0 to 30 days.
	// A: 100 shares for 10 days, then 70 shares for 20 days → 1000 + 1400 = 2400 share-days
	// B: 30 shares for 20 days → 600 share-days
	chain := testChainWithTx(t,
		types.Transaction{
			ID:          "tx1",
			Type:        types.TxTypeIssuance,
			PropertyID:  "prop-1",
			Recipient:   "inv-a",
			Quantity:    100,
			Nonce:       0,
			Timestamp:   0,
			Signature:   nil,
		},
		types.Transaction{
			ID:          "tx2",
			Type:        types.TxTypeTransfer,
			PropertyID:  "prop-1",
			Sender:      "inv-a",
			Recipient:   "inv-b",
			Quantity:    30,
			Nonce:       0,
			Timestamp:   10 * 86400,
			Signature:   nil,
		},
	)
	node := nodeWithChain(chain)
	intervals := node.reconstructIntervals("prop-1", 0, 30*86400)

	if len(intervals) != 3 {
		t.Fatalf("expected 3 intervals, got %d: %+v", len(intervals), intervals)
	}

	// Expect: [0,10d) A=100; [10d,30d) A=70; [10d,30d) B=30
	var a1, a2, b bool
	for _, iv := range intervals {
		switch {
		case iv.InvestorID == "inv-a" && iv.Shares == 100 && iv.StartTime == 0 && iv.EndTime == 10*86400:
			a1 = true
		case iv.InvestorID == "inv-a" && iv.Shares == 70 && iv.StartTime == 10*86400 && iv.EndTime == 30*86400:
			a2 = true
		case iv.InvestorID == "inv-b" && iv.Shares == 30 && iv.StartTime == 10*86400 && iv.EndTime == 30*86400:
			b = true
		}
	}
	if !a1 || !a2 || !b {
		t.Fatalf("missing expected intervals: %+v", intervals)
	}
}

func TestReconstructIntervalsClampedToPeriod(t *testing.T) {
	// Transfer happens before period start; interval should start at period start.
	chain := testChainWithTx(t,
		types.Transaction{
			ID:          "tx1",
			Type:        types.TxTypeIssuance,
			PropertyID:  "prop-1",
			Recipient:   "inv-a",
			Quantity:    100,
			Nonce:       0,
			Timestamp:   0,
			Signature:   nil,
		},
		types.Transaction{
			ID:          "tx2",
			Type:        types.TxTypeTransfer,
			PropertyID:  "prop-1",
			Sender:      "inv-a",
			Recipient:   "inv-b",
			Quantity:    40,
			Nonce:       0,
			Timestamp:   5 * 86400, // before period start
			Signature:   nil,
		},
	)
	node := nodeWithChain(chain)
	// Period: day 10 to day 30. A has 60, B has 40 throughout.
	intervals := node.reconstructIntervals("prop-1", 10*86400, 30*86400)
	if len(intervals) != 2 {
		t.Fatalf("expected 2 intervals, got %d: %+v", len(intervals), intervals)
	}
	for _, iv := range intervals {
		if iv.StartTime != 10*86400 || iv.EndTime != 30*86400 {
			t.Fatalf("interval not clamped to period: %+v", iv)
		}
	}
}

func TestDistributionWithTransfer(t *testing.T) {
	// Full integration: reconstruction + allocation.
	chain := testChainWithTx(t,
		types.Transaction{
			ID:          "tx1",
			Type:        types.TxTypeIssuance,
			PropertyID:  "prop-1",
			Recipient:   "inv-a",
			Quantity:    100,
			Nonce:       0,
			Timestamp:   0,
			Signature:   nil,
		},
		types.Transaction{
			ID:          "tx2",
			Type:        types.TxTypeTransfer,
			PropertyID:  "prop-1",
			Sender:      "inv-a",
			Recipient:   "inv-b",
			Quantity:    30,
			Nonce:       0,
			Timestamp:   10 * 86400,
			Signature:   nil,
		},
	)
	node := nodeWithChain(chain)
	intervals := node.reconstructIntervals("prop-1", 0, 30*86400)

	period := types.RentalPeriod{
		PropertyID: "prop-1",
		StartTime:  0,
		EndTime:    30 * 86400,
		GrossRent:  300000, // $3,000
		Expenses:   0,
		NetRent:    300000,
	}
	shareDays, _, err := distribution.ComputeShareDays(period, intervals)
	if err != nil {
		t.Fatalf("ComputeShareDays: %v", err)
	}
	allocs, err := distribution.Allocate(period, shareDays)
	if err != nil {
		t.Fatalf("Allocate: %v", err)
	}

	// A: 100*10 + 70*20 = 1000 + 1400 = 2400 share-days
	// B: 30*20 = 600 share-days
	// Total: 3000 share-days
	// A: 2400/3000 * 300000 = 240000 cents ($2,400)
	// B: 600/3000 * 300000 = 60000 cents ($600)
	expected := map[string]int64{"inv-a": 240000, "inv-b": 60000}
	total := int64(0)
	for _, a := range allocs {
		want, ok := expected[a.InvestorID]
		if !ok {
			t.Fatalf("unexpected investor %s", a.InvestorID)
		}
		if a.Amount != want {
			t.Errorf("investor %s: amount %d != expected %d", a.InvestorID, a.Amount, want)
		}
		total += a.Amount
	}
	if total != 300000 {
		t.Errorf("total %d != net rent 300000", total)
	}
}
