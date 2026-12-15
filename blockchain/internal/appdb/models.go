package appdb

import "time"

// Role is a system user role.
type Role string

const (
	RoleInvestor     Role = "investor"
	RoleAdministrator Role = "administrator"
	RolePropertyManager Role = "property_manager"
	RoleValidator    Role = "validator"
)

// Investor is an off-chain investor profile.
type Investor struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	PublicKey string    `json:"public_key"` // hex ed25519 public key
	CreatedAt time.Time `json:"created_at"`
}

// Administrator is an off-chain administrator profile.
type Administrator struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Property is an off-chain property record (descriptive data only; ledger copy is in SQLite).
type Property struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Address          string    `json:"address"`
	AuthorizedSupply int64     `json:"authorized_supply"`
	IssuedSupply     int64     `json:"issued_supply"`
	Active           bool      `json:"active"`
	CreatedAt        time.Time `json:"created_at"`
	OwnerAdminID     string    `json:"owner_admin_id"`
}

// ShareIssuance records an authorised share issuance event.
type ShareIssuance struct {
	ID           string    `json:"id"`
	PropertyID   string    `json:"property_id"`
	InvestorID   string    `json:"investor_id"`
	Quantity     int64     `json:"quantity"`
	TransactionID string   `json:"transaction_id"` // on-chain tx id
	IssuedAt     time.Time `json:"issued_at"`
}

// ShareTransfer records a share transfer event.
type ShareTransfer struct {
	ID            string    `json:"id"`
	PropertyID    string    `json:"property_id"`
	SenderID      string    `json:"sender_id"`
	RecipientID   string    `json:"recipient_id"`
	Quantity      int64     `json:"quantity"`
	Nonce         int64     `json:"nonce"`
	TransactionID string    `json:"transaction_id"` // on-chain tx id
	TransferredAt time.Time `json:"transferred_at"`
}

// RentalPeriod is a tenancy window with net distributable rent.
type RentalPeriod struct {
	ID          string    `json:"id"`
	PropertyID  string    `json:"property_id"`
	StartTime   int64     `json:"start_time"`
	EndTime     int64     `json:"end_time"`
	GrossRent   int64     `json:"gross_rent"`    // cents
	Expenses    int64     `json:"expenses"`      // cents
	NetRent     int64     `json:"net_rent"`      // cents
	Status      string    `json:"status"`        // open, distributed, closed
	CreatedAt   time.Time `json:"created_at"`
}

// Expense is an authorised expense submitted by a property manager.
type Expense struct {
	ID            string    `json:"id"`
	RentalPeriodID string   `json:"rental_period_id"`
	Description   string    `json:"description"`
	Amount        int64     `json:"amount"`        // cents
	SubmittedBy   string    `json:"submitted_by"`
	ReceiptRef    string    `json:"receipt_ref"`   // off-chain document reference
	CreatedAt     time.Time `json:"created_at"`
}

// Distribution is a computed rental distribution for a rental period.
type Distribution struct {
	ID             string    `json:"id"`
	RentalPeriodID string    `json:"rental_period_id"`
	TotalNetRent   int64     `json:"total_net_rent"`   // cents
	TotalShareDays float64   `json:"total_share_days"`
	ComputedAt     time.Time `json:"computed_at"`
	TransactionID  string    `json:"transaction_id"`   // on-chain distribution tx id
}

// Allocation is a per-investor rent allocation within a distribution.
type Allocation struct {
	ID              string    `json:"id"`
	DistributionID  string    `json:"distribution_id"`
	InvestorID      string    `json:"investor_id"`
	ShareDays       float64   `json:"share_days"`
	AmountCents     int64     `json:"amount_cents"`
}

// User is a system auth account.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         Role      `json:"role"`
	InvestorID   string    `json:"investor_id,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
