package blockchain

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"fairrate/blockchain/internal/crypto"
	"fairrate/blockchain/pkg/types"
)

// Block is a single committed unit of the ledger.
type Block struct {
	Index        int64            `json:"index"`
	Timestamp    int64            `json:"timestamp"`
	Transactions []types.Transaction `json:"transactions"`
	PrevHash     string           `json:"prev_hash"`
	Hash         string           `json:"hash"`
	MerkleRoot   string           `json:"merkle_root"`
	Validator    string           `json:"validator"`      // pubkey hex of the proposing validator
	Signature    []byte           `json:"signature"`      // validator's signature over the block hash
	View         int64            `json:"view"`           // PBFT view number
	Round        int64            `json:"round"`          // proposal round within view
}

// ComputeHash hashes the block header (excluding signature).
func (b *Block) ComputeHash() string {
	data, _ := json.Marshal(struct {
		Index        int64    `json:"index"`
		Timestamp    int64    `json:"timestamp"`
		Transactions []string `json:"transactions"`
		PrevHash     string   `json:"prev_hash"`
		MerkleRoot   string   `json:"merkle_root"`
		Validator    string   `json:"validator"`
		View         int64    `json:"view"`
		Round        int64    `json:"round"`
	}{
		Index:        b.Index,
		Timestamp:    b.Timestamp,
		Transactions: txHashes(b.Transactions),
		PrevHash:     b.PrevHash,
		MerkleRoot:   b.MerkleRoot,
		Validator:    b.Validator,
		View:         b.View,
		Round:        b.Round,
	})
	return hex.EncodeToString(crypto.HashBytes(data))
}

// ComputeMerkleRoot builds a Merkle root over the transaction hashes.
func (b *Block) ComputeMerkleRoot() string {
	hashes := txHashes(b.Transactions)
	if len(hashes) == 0 {
		return hex.EncodeToString(crypto.HashBytes([]byte{}))
	}
	return merkleRoot(hashes)
}

// SignHash returns the bytes a validator signs for this block.
func (b *Block) SignHash() []byte {
	return []byte(b.ComputeHash() + "|" + b.MerkleRoot)
}

// ValidateHeader checks internal block consistency (hash, merkle root, chain linkage).
func (b *Block) ValidateHeader(prevHash string, expectedIndex int64) error {
	if b.Index != expectedIndex {
		return fmt.Errorf("block index %d != expected %d", b.Index, expectedIndex)
	}
	if b.PrevHash != prevHash {
		return fmt.Errorf("prev hash mismatch")
	}
	if b.Hash != b.ComputeHash() {
		return fmt.Errorf("block hash mismatch")
	}
	if b.MerkleRoot != b.ComputeMerkleRoot() {
		return fmt.Errorf("merkle root mismatch")
	}
	return nil
}

// txHashes returns hex hashes of the block's transactions, sorted for determinism.
func txHashes(txs []types.Transaction) []string {
	out := make([]string, len(txs))
	for i, tx := range txs {
		out[i] = tx.Hash()
	}
	sort.Strings(out)
	return out
}

// merkleRoot computes a binary Merkle root over sorted leaf hashes.
func merkleRoot(leaves []string) string {
	if len(leaves) == 0 {
		return hex.EncodeToString(crypto.HashBytes([]byte{}))
	}
	level := make([]string, len(leaves))
	copy(level, leaves)
	for len(level) > 1 {
		var next []string
		if len(level)%2 == 1 {
			level = append(level, level[len(level)-1]) // duplicate last for odd count
		}
		for i := 0; i < len(level); i += 2 {
			combined := level[i] + level[i+1]
			next = append(next, hex.EncodeToString(crypto.HashBytes([]byte(combined))))
		}
		level = next
	}
	return level[0]
}

// IsGenesis reports whether the block is the genesis block.
func (b *Block) IsGenesis() bool {
	return b.Index == 0 && b.PrevHash == strings.Repeat("0", 64)
}
