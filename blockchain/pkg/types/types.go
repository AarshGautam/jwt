package types

import (
	"encoding/hex"
	"encoding/json"

	"fairrate/blockchain/internal/crypto"
)

// TransactionType categorises on-chain state changes.
type TransactionType string

const (
	TxTypeIssuance      TransactionType = "issuance"      // administrator-authorised share creation
	TxTypeTransfer      TransactionType = "transfer"      // investor-signed share transfer
	TxTypeDistribution  TransactionType = "distribution"  // rental income allocation
)

// Transaction is a cryptographically signed state transition recorded on-chain.
type Transaction struct {
	ID          string         `json:"id"`
	Type        TransactionType `json:"type"`
	PropertyID  string         `json:"property_id"`
	Sender      string         `json:"sender"`      // empty for issuance/distribution
	Recipient   string         `json:"recipient"`   // empty for distribution
	Quantity    int64          `json:"quantity"`    // shares (positive); units for distribution
	Nonce       int64          `json:"nonce"`
	Timestamp   int64          `json:"timestamp"`
	Signature   []byte         `json:"signature"`
	Payload     []byte         `json:"payload"`     // off-chain reference (rental receipt id, etc.)
}

// Hash returns a deterministic SHA-256 digest of the transaction (excluding signature).
func (tx *Transaction) Hash() string {
	data, _ := json.Marshal(struct {
		ID         string         `json:"id"`
		Type       TransactionType `json:"type"`
		PropertyID string         `json:"property_id"`
		Sender     string         `json:"sender"`
		Recipient  string         `json:"recipient"`
		Quantity   int64          `json:"quantity"`
		Nonce      int64          `json:"nonce"`
		Timestamp  int64          `json:"timestamp"`
		Payload    []byte         `json:"payload"`
	}{
		ID:         tx.ID,
		Type:       tx.Type,
		PropertyID: tx.PropertyID,
		Sender:     tx.Sender,
		Recipient:  tx.Recipient,
		Quantity:   tx.Quantity,
		Nonce:      tx.Nonce,
		Timestamp:  tx.Timestamp,
		Payload:    tx.Payload,
	})
	return hex.EncodeToString(crypto.HashBytes(data))
}

// Property is a real estate asset whose fractional ownership is tracked on-chain.
type Property struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Address         string `json:"address"`
	AuthorizedSupply int64  `json:"authorized_supply"` // total shares that may ever be issued
	IssuedSupply    int64  `json:"issued_supply"`     // shares currently issued
	Active          bool   `json:"active"`            // inactive properties reject transfers
	CreatedAt       int64  `json:"created_at"`
	Owner           string `json:"owner"`             // administrator who registered it
}

// Balance is an investor's share position in a property.
type Balance struct {
	PropertyID string `json:"property_id"`
	InvestorID string `json:"investor_id"`
	Shares     int64  `json:"shares"`
}

// OwnershipInterval records a contiguous period an investor held shares in a property.
type OwnershipInterval struct {
	PropertyID  string `json:"property_id"`
	InvestorID  string `json:"investor_id"`
	Shares      int64  `json:"shares"`
	StartTime   int64  `json:"start_time"`   // unix seconds
	EndTime     int64  `json:"end_time"`     // unix seconds (exclusive)
}

// ShareDay is shares held multiplied by duration in days.
type ShareDay struct {
	InvestorID string  `json:"investor_id"`
	ShareDays  float64 `json:"share_days"`
}

// Allocation is a deterministic rent allocation for an investor.
type Allocation struct {
	InvestorID  string  `json:"investor_id"`
	PropertyID  string  `json:"property_id"`
	ShareDays   float64 `json:"share_days"`
	Amount      int64   `json:"amount"` // integer monetary units (cents)
}

// RentalPeriod describes a tenancy window over which net rent is distributable.
type RentalPeriod struct {
	PropertyID  string `json:"property_id"`
	StartTime   int64  `json:"start_time"`
	EndTime     int64  `json:"end_time"`
	GrossRent   int64  `json:"gross_rent"`     // integer monetary units
	Expenses    int64  `json:"expenses"`       // authorised expenses, taxes, reserves
	NetRent     int64  `json:"net_rent"`       // gross - expenses
}
