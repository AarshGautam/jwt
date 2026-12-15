package blockchain

import (
	"sync"

	"fairrate/blockchain/pkg/types"
)

// TxPool holds unverified transactions awaiting consensus inclusion.
type TxPool struct {
	mu   sync.RWMutex
	txs  map[string]*types.Transaction // tx id -> transaction
	order []string                       // insertion order
}

// NewTxPool creates an empty transaction pool.
func NewTxPool() *TxPool {
	return &TxPool{
		txs:   make(map[string]*types.Transaction),
		order: make([]string, 0),
	}
}

// Add inserts a transaction if not already present.
func (p *TxPool) Add(tx *types.Transaction) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.txs[tx.ID]; exists {
		return false
	}
	p.txs[tx.ID] = tx
	p.order = append(p.order, tx.ID)
	return true
}

// Get returns a transaction by id.
func (p *TxPool) Get(id string) (*types.Transaction, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	tx, ok := p.txs[id]
	return tx, ok
}

// Remove deletes a transaction by id.
func (p *TxPool) Remove(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.txs, id)
	for i, tid := range p.order {
		if tid == id {
			p.order = append(p.order[:i], p.order[i+1:]...)
			break
		}
	}
}

// Pending returns up to limit transactions in insertion order.
func (p *TxPool) Pending(limit int) []*types.Transaction {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if limit <= 0 || limit > len(p.order) {
		limit = len(p.order)
	}
	out := make([]*types.Transaction, limit)
	for i, id := range p.order[:limit] {
		out[i] = p.txs[id]
	}
	return out
}

// Len returns the number of pending transactions.
func (p *TxPool) Len() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.order)
}

// Contains reports whether a tx id is in the pool.
func (p *TxPool) Contains(id string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	_, ok := p.txs[id]
	return ok
}

// Clear removes the given ids from the pool.
func (p *TxPool) Clear(ids []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	idset := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		idset[id] = struct{}{}
	}
	var kept []string
	for _, id := range p.order {
		if _, drop := idset[id]; drop {
			delete(p.txs, id)
		} else {
			kept = append(kept, id)
		}
	}
	p.order = kept
}
