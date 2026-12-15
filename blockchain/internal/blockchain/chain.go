package blockchain

import (
	"errors"
	"fmt"
	"sync"

	"fairrate/blockchain/pkg/types"
)

// Chain is an in-memory, append-only ledger of committed blocks.
type Chain struct {
	mu      sync.RWMutex
	blocks  []*Block
	height  int64
	topHash string
}

// NewChain creates a chain seeded with a genesis block.
func NewChain(genesis *Block) *Chain {
	return &Chain{
		blocks:  []*Block{genesis},
		height:  genesis.Index,
		topHash: genesis.Hash,
	}
}

// Genesis returns the genesis block.
func (c *Chain) Genesis() *Block {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.blocks[0]
}

// Height returns the index of the tip block.
func (c *Chain) Height() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.height
}

// Tip returns the tip block.
func (c *Chain) Tip() *Block {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.blocks[len(c.blocks)-1]
}

// TopHash returns the hash of the tip block.
func (c *Chain) TopHash() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.topHash
}

// Get returns the block at index, or nil if out of range.
func (c *Chain) Get(index int64) *Block {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if index < 0 || index > c.height {
		return nil
	}
	return c.blocks[index]
}

// Append adds a validated block to the tip.
func (c *Chain) Append(block *Block) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if block.Index != c.height+1 {
		return fmt.Errorf("cannot append block %d at height %d", block.Index, c.height)
	}
	if block.PrevHash != c.topHash {
		return errors.New("prev hash does not match chain tip")
	}
	c.blocks = append(c.blocks, block)
	c.height = block.Index
	c.topHash = block.Hash
	return nil
}

// Replace swaps the chain with a longer valid chain supplied by peers (recovery/sync).
func (c *Chain) Replace(blocks []*Block) error {
	if len(blocks) == 0 {
		return errors.New("empty chain replacement")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.blocks = blocks
	c.height = blocks[len(blocks)-1].Index
	c.topHash = blocks[len(blocks)-1].Hash
	return nil
}

// ChainTipHash is registered by the validator node to report the current tip
// hash for consensus block-header linkage validation during recovery.
var ChainTipHash func() string

// Slice returns a copy of blocks from start (inclusive) to end (exclusive).
func (c *Chain) Slice(start, end int64) []*Block {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if start < 0 {
		start = 0
	}
	if end > c.height+1 {
		end = c.height + 1
	}
	if start >= end {
		return nil
	}
	out := make([]*Block, end-start)
	copy(out, c.blocks[start:end])
	return out
}

var _ = types.Transaction{}
