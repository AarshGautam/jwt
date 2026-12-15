package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"

	_ "github.com/mattn/go-sqlite3"

	"fairrate/blockchain/internal/blockchain"
	"fairrate/blockchain/pkg/types"
)

// DB persists blocks, transactions and ownership state in SQLite.
type DB struct {
	*sql.DB
}

// Open creates (or opens) a SQLite database at path and initialises schema.
func Open(path string) (*DB, error) {
	conn, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(); err != nil {
		return nil, err
	}
	db := &DB{conn}
	if err := db.initSchema(); err != nil {
		return nil, err
	}
	return db, nil
}

func (db *DB) initSchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS blocks (
			index INTEGER PRIMARY KEY,
			hash TEXT NOT NULL UNIQUE,
			prev_hash TEXT NOT NULL,
			merkle_root TEXT NOT NULL,
			validator TEXT NOT NULL,
			view INTEGER NOT NULL,
			round INTEGER NOT NULL,
			timestamp INTEGER NOT NULL,
			payload TEXT NOT NULL,
			signature BLOB
		);`,
		`CREATE TABLE IF NOT EXISTS transactions (
			id TEXT PRIMARY KEY,
			type TEXT NOT NULL,
			property_id TEXT NOT NULL,
			sender TEXT,
			recipient TEXT,
			quantity INTEGER NOT NULL,
			nonce INTEGER NOT NULL,
			timestamp INTEGER NOT NULL,
			block_index INTEGER NOT NULL,
			signature BLOB,
			payload BLOB
		);`,
		`CREATE TABLE IF NOT EXISTS balances (
			property_id TEXT NOT NULL,
			investor_id TEXT NOT NULL,
			shares INTEGER NOT NULL,
			PRIMARY KEY (property_id, investor_id)
		);`,
		`CREATE TABLE IF NOT EXISTS properties (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			address TEXT NOT NULL,
			authorized_supply INTEGER NOT NULL,
			issued_supply INTEGER NOT NULL,
			active INTEGER NOT NULL,
			created_at INTEGER NOT NULL,
			owner TEXT NOT NULL,
			payload TEXT
		);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

// SaveBlock persists a committed block and its transactions.
func (db *DB) SaveBlock(block *blockchain.Block) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	payload, _ := json.Marshal(block)
	sig := block.Signature
	if sig == nil {
		sig = []byte{}
	}
	_, err = tx.Exec(
		`INSERT OR REPLACE INTO blocks (index, hash, prev_hash, merkle_root, validator, view, round, timestamp, payload, signature)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		block.Index, block.Hash, block.PrevHash, block.MerkleRoot, block.Validator,
		block.View, block.Round, block.Timestamp, payload, sig,
	)
	if err != nil {
		return err
	}
	for _, t := range block.Transactions {
		tSig := t.Signature
		if tSig == nil {
			tSig = []byte{}
		}
		tPayload := t.Payload
		if tPayload == nil {
			tPayload = []byte{}
		}
		_, err = tx.Exec(
			`INSERT OR REPLACE INTO transactions (id, type, property_id, sender, recipient, quantity, nonce, timestamp, block_index, signature, payload)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.ID, t.Type, t.PropertyID, t.Sender, t.Recipient, t.Quantity, t.Nonce,
			t.Timestamp, block.Index, tSig, tPayload,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveProperty persists a property record.
func (db *DB) SaveProperty(p *types.Property) error {
	active := 0
	if p.Active {
		active = 1
	}
	payload, _ := json.Marshal(p)
	_, err := db.Exec(
		`INSERT OR REPLACE INTO properties (id, name, address, authorized_supply, issued_supply, active, created_at, owner, payload)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Address, p.AuthorizedSupply, p.IssuedSupply, active,
		p.CreatedAt, p.Owner, payload,
	)
	return err
}

// SaveBalances persists a batch of balance updates.
func (db *DB) SaveBalances(updates []types.Balance) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, b := range updates {
		_, err = tx.Exec(
			`INSERT OR REPLACE INTO balances (property_id, investor_id, shares) VALUES (?, ?, ?)`,
			b.PropertyID, b.InvestorID, b.Shares,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LoadBlocks loads all committed blocks in index order (for recovery/sync).
func (db *DB) LoadBlocks() ([]*blockchain.Block, error) {
	rows, err := db.Query(`SELECT payload FROM blocks ORDER BY index ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var blocks []*blockchain.Block
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var b blockchain.Block
		if err := json.Unmarshal([]byte(payload), &b); err != nil {
			return nil, err
		}
		blocks = append(blocks, &b)
	}
	return blocks, rows.Err()
}

// LoadProperties loads all registered properties.
func (db *DB) LoadProperties() ([]*types.Property, error) {
	rows, err := db.Query(`SELECT payload FROM properties`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var props []*types.Property
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var p types.Property
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return nil, err
		}
		props = append(props, &p)
	}
	return props, rows.Err()
}

// LoadBalances loads all investor balances.
func (db *DB) LoadBalances() ([]types.Balance, error) {
	rows, err := db.Query(`SELECT property_id, investor_id, shares FROM balances`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.Balance
	for rows.Next() {
		var b types.Balance
		if err := rows.Scan(&b.PropertyID, &b.InvestorID, &b.Shares); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

var _ = log.Println
var _ = fmt.Sprintf
