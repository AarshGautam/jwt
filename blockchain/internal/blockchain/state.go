package blockchain

import (
	"errors"
	"fmt"
	"sync"

	"fairrate/blockchain/pkg/types"
)

// State is the current ownership state tracked by each validator.
// Balances[propertyID][investorID] = shares.
type State struct {
	mu               sync.RWMutex
	Balances         map[string]map[string]int64  // property -> investor -> shares
	AuthorizedSupply map[string]int64             // property -> total authorised supply
	IssuedSupply     map[string]int64             // property -> shares issued
	Nonces           map[string]int64             // investor -> next transfer nonce
	InvestorKeys     map[string][]byte            // investor id -> ed25519 public key bytes
	Properties       map[string]*types.Property   // property id -> property
	Active           map[string]bool              // property id -> active flag
}

// NewState creates an empty ownership state.
func NewState() *State {
	return &State{
		Balances:         make(map[string]map[string]int64),
		AuthorizedSupply: make(map[string]int64),
		IssuedSupply:     make(map[string]int64),
		Nonces:           make(map[string]int64),
		InvestorKeys:     make(map[string][]byte),
		Properties:       make(map[string]*types.Property),
		Active:           make(map[string]bool),
	}
}

// GetInvestorKey returns an investor's registered ed25519 public key.
func (s *State) GetInvestorKey(investorID string) ([]byte, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	k, ok := s.InvestorKeys[investorID]
	return k, ok
}

// SetInvestorKey registers an investor's ed25519 public key.
func (s *State) SetInvestorKey(investorID string, pubKey []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.InvestorKeys[investorID] = pubKey
}

// GetBalance returns an investor's share count in a property.
func (s *State) GetBalance(propertyID, investorID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if props, ok := s.Balances[propertyID]; ok {
		return props[investorID]
	}
	return 0
}

// SetBalance sets an investor's share count in a property.
func (s *State) SetBalance(propertyID, investorID string, shares int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Balances[propertyID] == nil {
		s.Balances[propertyID] = make(map[string]int64)
	}
	s.Balances[propertyID][investorID] = shares
}

// AddShares adds shares to an investor's balance.
func (s *State) AddShares(propertyID, investorID string, shares int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Balances[propertyID] == nil {
		s.Balances[propertyID] = make(map[string]int64)
	}
	s.Balances[propertyID][investorID] += shares
}

// SubShares subtracts shares from an investor's balance.
func (s *State) SubShares(propertyID, investorID string, shares int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Balances[propertyID] == nil {
		return errors.New("property has no balances")
	}
	current := s.Balances[propertyID][investorID]
	if current < shares {
		return fmt.Errorf("insufficient balance: %d < %d", current, shares)
	}
	s.Balances[propertyID][investorID] = current - shares
	return nil
}

// GetAuthorizedSupply returns the authorised share supply for a property.
func (s *State) GetAuthorizedSupply(propertyID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.AuthorizedSupply[propertyID]
}

// GetIssuedSupply returns the issued share supply for a property.
func (s *State) GetIssuedSupply(propertyID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.IssuedSupply[propertyID]
}

// GetProperty returns the property record if registered.
func (s *State) GetProperty(propertyID string) (*types.Property, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.Properties[propertyID]
	return p, ok
}

// IsActive returns whether a property accepts transfers.
func (s *State) IsActive(propertyID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Active[propertyID]
}

// GetNonce returns the next transfer nonce for an investor.
func (s *State) GetNonce(investorID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Nonces[investorID]
}

// IncrementNonce advances an investor's transfer nonce.
func (s *State) IncrementNonce(investorID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Nonces[investorID]++
}

// RegisterProperty stores a property record and its authorised supply.
func (s *State) RegisterProperty(p *types.Property) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Properties[p.ID] = p
	s.AuthorizedSupply[p.ID] = p.AuthorizedSupply
	s.IssuedSupply[p.ID] = p.IssuedSupply
	s.Active[p.ID] = p.Active
	if s.Balances[p.ID] == nil {
		s.Balances[p.ID] = make(map[string]int64)
	}
}

// UpdateIssuedSupply adjusts the issued supply for a property.
func (s *State) UpdateIssuedSupply(propertyID string, delta int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.IssuedSupply[propertyID] += delta
}

// SetActive toggles a property's active flag.
func (s *State) SetActive(propertyID string, active bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Active[propertyID] = active
}

// SnapshotBalances returns a copy of all balances for distribution calculation.
func (s *State) SnapshotBalances() map[string]map[string]int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]map[string]int64, len(s.Balances))
	for pid, investors := range s.Balances {
		cp := make(map[string]int64, len(investors))
		for iid, shares := range investors {
			cp[iid] = shares
		}
		out[pid] = cp
	}
	return out
}
