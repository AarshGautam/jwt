package appdb

import (
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"time"

	// pgx stdlib is a pure-Go PostgreSQL driver (no CGO).
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Store is the off-chain application data store.
type Store interface {
	// Investors
	CreateInvestor(inv *Investor) error
	GetInvestor(id string) (*Investor, error)
	GetInvestorByEmail(email string) (*Investor, error)
	ListInvestors() ([]*Investor, error)
	UpdateInvestorPublicKey(id, publicKey string) error

	// Administrators
	CreateAdministrator(admin *Administrator) error
	GetAdministrator(id string) (*Administrator, error)
	ListAdministrators() ([]*Administrator, error)

	// Properties
	CreateProperty(p *Property) error
	GetProperty(id string) (*Property, error)
	ListProperties() ([]*Property, error)
	UpdatePropertySupply(id string, issuedSupply int64) error
	SetPropertyActive(id string, active bool) error

	// Share events
	CreateShareIssuance(iss *ShareIssuance) error
	ListShareIssuances(propertyID string) ([]*ShareIssuance, error)
	CreateShareTransfer(tr *ShareTransfer) error
	ListShareTransfers(propertyID string) ([]*ShareTransfer, error)

	// Users / auth
	CreateUser(u *User) error
	GetUserByEmail(email string) (*User, error)
	GetUser(id string) (*User, error)

	// Rental periods
	CreateRentalPeriod(rp *RentalPeriod) error
	GetRentalPeriod(id string) (*RentalPeriod, error)
	ListRentalPeriods(propertyID string) ([]*RentalPeriod, error)
	UpdateRentalPeriodRent(id string, grossRent, expenses, netRent int64) error
	SetRentalPeriodStatus(id, status string) error

	// Expenses
	CreateExpense(e *Expense) error
	ListExpenses(rentalPeriodID string) ([]*Expense, error)

	// Distributions / allocations
	CreateDistribution(d *Distribution) error
	GetDistribution(id string) (*Distribution, error)
	ListDistributions(rentalPeriodID string) ([]*Distribution, error)
	CreateAllocation(a *Allocation) error
	ListAllocations(distributionID string) ([]*Allocation, error)

	Close() error
}

// pgStore is the PostgreSQL-backed Store implementation.
type pgStore struct {
	db *sql.DB
}

// NewStore opens a PostgreSQL connection pool and runs the schema.
func NewStore(dsn string) (Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(10)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	s := &pgStore{db: db}
	if err := s.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	log.Printf("[appdb] postgres store connected")
	return s, nil
}

func (s *pgStore) initSchema() error {
	// DDL is executed from schema.sql. The file is read at runtime to keep
	// the package dependency-light (no embed required for older Go versions).
	// For now we run the statements individually so the source of truth stays
	// in schema.sql and can be applied via psql as well.
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id VARCHAR(64) PRIMARY KEY,
			email VARCHAR(255) NOT NULL UNIQUE,
			password_hash VARCHAR(255) NOT NULL,
			role VARCHAR(32) NOT NULL CHECK (role IN ('investor','administrator','property_manager','validator')),
			investor_id VARCHAR(64),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);`,
		`CREATE TABLE IF NOT EXISTS investors (
			id VARCHAR(64) PRIMARY KEY,
			email VARCHAR(255) NOT NULL UNIQUE,
			name VARCHAR(255) NOT NULL,
			public_key VARCHAR(128),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);`,
		`CREATE TABLE IF NOT EXISTS administrators (
			id VARCHAR(64) PRIMARY KEY,
			email VARCHAR(255) NOT NULL UNIQUE,
			name VARCHAR(255) NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);`,
		`CREATE TABLE IF NOT EXISTS properties (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			address TEXT NOT NULL,
			authorized_supply BIGINT NOT NULL CHECK (authorized_supply > 0),
			issued_supply BIGINT NOT NULL DEFAULT 0 CHECK (issued_supply >= 0),
			active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			owner_admin_id VARCHAR(64) NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS share_issuances (
			id VARCHAR(64) PRIMARY KEY,
			property_id VARCHAR(64) NOT NULL,
			investor_id VARCHAR(64) NOT NULL,
			quantity BIGINT NOT NULL CHECK (quantity > 0),
			transaction_id VARCHAR(64),
			issued_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);`,
		`CREATE TABLE IF NOT EXISTS share_transfers (
			id VARCHAR(64) PRIMARY KEY,
			property_id VARCHAR(64) NOT NULL,
			sender_id VARCHAR(64) NOT NULL,
			recipient_id VARCHAR(64) NOT NULL,
			quantity BIGINT NOT NULL CHECK (quantity > 0),
			nonce BIGINT NOT NULL,
			transaction_id VARCHAR(64),
			transferred_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);`,
		`CREATE TABLE IF NOT EXISTS rental_periods (
			id VARCHAR(64) PRIMARY KEY,
			property_id VARCHAR(64) NOT NULL,
			start_time BIGINT NOT NULL,
			end_time BIGINT NOT NULL,
			gross_rent BIGINT NOT NULL DEFAULT 0,
			expenses BIGINT NOT NULL DEFAULT 0,
			net_rent BIGINT NOT NULL DEFAULT 0,
			status VARCHAR(32) NOT NULL DEFAULT 'open',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);`,
		`CREATE TABLE IF NOT EXISTS expenses (
			id VARCHAR(64) PRIMARY KEY,
			rental_period_id VARCHAR(64) NOT NULL,
			description VARCHAR(255) NOT NULL,
			amount BIGINT NOT NULL CHECK (amount >= 0),
			submitted_by VARCHAR(64) NOT NULL,
			receipt_ref VARCHAR(255),
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);`,
		`CREATE TABLE IF NOT EXISTS distributions (
			id VARCHAR(64) PRIMARY KEY,
			rental_period_id VARCHAR(64) NOT NULL,
			total_net_rent BIGINT NOT NULL,
			total_share_days DOUBLE PRECISION NOT NULL,
			computed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			transaction_id VARCHAR(64)
		);`,
		`CREATE TABLE IF NOT EXISTS allocations (
			id VARCHAR(64) PRIMARY KEY,
			distribution_id VARCHAR(64) NOT NULL,
			investor_id VARCHAR(64) NOT NULL,
			share_days DOUBLE PRECISION NOT NULL,
			amount_cents BIGINT NOT NULL CHECK (amount_cents >= 0)
		);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_share_issuances_property ON share_issuances(property_id);`,
		`CREATE INDEX IF NOT EXISTS idx_share_issuances_investor ON share_issuances(investor_id);`,
		`CREATE INDEX IF NOT EXISTS idx_share_transfers_property ON share_transfers(property_id);`,
		`CREATE INDEX IF NOT EXISTS idx_share_transfers_sender ON share_transfers(sender_id);`,
		`CREATE INDEX IF NOT EXISTS idx_share_transfers_recipient ON share_transfers(recipient_id);`,
		`CREATE INDEX IF NOT EXISTS idx_rental_periods_property ON rental_periods(property_id);`,
		`CREATE INDEX IF NOT EXISTS idx_expenses_period ON expenses(rental_period_id);`,
		`CREATE INDEX IF NOT EXISTS idx_allocations_distribution ON allocations(distribution_id);`,
		`CREATE INDEX IF NOT EXISTS idx_allocations_investor ON allocations(investor_id);`,
	}
	for _, stmt := range indexes {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// ---------- investors ----------

func (s *pgStore) CreateInvestor(inv *Investor) error {
	_, err := s.db.Exec(
		`INSERT INTO investors (id, email, name, public_key, created_at) VALUES ($1, $2, $3, $4, $5)`,
		inv.ID, inv.Email, inv.Name, inv.PublicKey, inv.CreatedAt,
	)
	return err
}

func (s *pgStore) GetInvestor(id string) (*Investor, error) {
	inv := &Investor{}
	err := s.db.QueryRow(
		`SELECT id, email, name, public_key, created_at FROM investors WHERE id = $1`,
		id,
	).Scan(&inv.ID, &inv.Email, &inv.Name, &inv.PublicKey, &inv.CreatedAt)
	if err != nil {
		return nil, err
	}
	return inv, nil
}

func (s *pgStore) GetInvestorByEmail(email string) (*Investor, error) {
	inv := &Investor{}
	err := s.db.QueryRow(
		`SELECT id, email, name, public_key, created_at FROM investors WHERE email = $1`,
		email,
	).Scan(&inv.ID, &inv.Email, &inv.Name, &inv.PublicKey, &inv.CreatedAt)
	if err != nil {
		return nil, err
	}
	return inv, nil
}

func (s *pgStore) ListInvestors() ([]*Investor, error) {
	rows, err := s.db.Query(`SELECT id, email, name, public_key, created_at FROM investors ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Investor
	for rows.Next() {
		inv := &Investor{}
		if err := rows.Scan(&inv.ID, &inv.Email, &inv.Name, &inv.PublicKey, &inv.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (s *pgStore) UpdateInvestorPublicKey(id, publicKey string) error {
	_, err := s.db.Exec(`UPDATE investors SET public_key = $1 WHERE id = $2`, publicKey, id)
	return err
}

// ---------- administrators ----------

func (s *pgStore) CreateAdministrator(admin *Administrator) error {
	_, err := s.db.Exec(
		`INSERT INTO administrators (id, email, name, created_at) VALUES ($1, $2, $3, $4)`,
		admin.ID, admin.Email, admin.Name, admin.CreatedAt,
	)
	return err
}

func (s *pgStore) GetAdministrator(id string) (*Administrator, error) {
	a := &Administrator{}
	err := s.db.QueryRow(
		`SELECT id, email, name, created_at FROM administrators WHERE id = $1`,
		id,
	).Scan(&a.ID, &a.Email, &a.Name, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (s *pgStore) ListAdministrators() ([]*Administrator, error) {
	rows, err := s.db.Query(`SELECT id, email, name, created_at FROM administrators ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Administrator
	for rows.Next() {
		a := &Administrator{}
		if err := rows.Scan(&a.ID, &a.Email, &a.Name, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------- properties ----------

func (s *pgStore) CreateProperty(p *Property) error {
	_, err := s.db.Exec(
		`INSERT INTO properties (id, name, address, authorized_supply, issued_supply, active, created_at, owner_admin_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		p.ID, p.Name, p.Address, p.AuthorizedSupply, p.IssuedSupply, p.Active, p.CreatedAt, p.OwnerAdminID,
	)
	return err
}

func (s *pgStore) GetProperty(id string) (*Property, error) {
	p := &Property{}
	var active bool
	err := s.db.QueryRow(
		`SELECT id, name, address, authorized_supply, issued_supply, active, created_at, owner_admin_id FROM properties WHERE id = $1`,
		id,
	).Scan(&p.ID, &p.Name, &p.Address, &p.AuthorizedSupply, &p.IssuedSupply, &active, &p.CreatedAt, &p.OwnerAdminID)
	p.Active = active
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (s *pgStore) ListProperties() ([]*Property, error) {
	rows, err := s.db.Query(`SELECT id, name, address, authorized_supply, issued_supply, active, created_at, owner_admin_id FROM properties ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Property
	for rows.Next() {
		p := &Property{}
		var active bool
		if err := rows.Scan(&p.ID, &p.Name, &p.Address, &p.AuthorizedSupply, &p.IssuedSupply, &active, &p.CreatedAt, &p.OwnerAdminID); err != nil {
			return nil, err
		}
		p.Active = active
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *pgStore) UpdatePropertySupply(id string, issuedSupply int64) error {
	_, err := s.db.Exec(`UPDATE properties SET issued_supply = $1 WHERE id = $2`, issuedSupply, id)
	return err
}

func (s *pgStore) SetPropertyActive(id string, active bool) error {
	_, err := s.db.Exec(`UPDATE properties SET active = $1 WHERE id = $2`, active, id)
	return err
}

// ---------- share events ----------

func (s *pgStore) CreateShareIssuance(iss *ShareIssuance) error {
	_, err := s.db.Exec(
		`INSERT INTO share_issuances (id, property_id, investor_id, quantity, transaction_id, issued_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		iss.ID, iss.PropertyID, iss.InvestorID, iss.Quantity, iss.TransactionID, iss.IssuedAt,
	)
	return err
}

func (s *pgStore) ListShareIssuances(propertyID string) ([]*ShareIssuance, error) {
	rows, err := s.db.Query(
		`SELECT id, property_id, investor_id, quantity, transaction_id, issued_at FROM share_issuances WHERE property_id = $1 ORDER BY issued_at`,
		propertyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ShareIssuance
	for rows.Next() {
		iss := &ShareIssuance{}
		if err := rows.Scan(&iss.ID, &iss.PropertyID, &iss.InvestorID, &iss.Quantity, &iss.TransactionID, &iss.IssuedAt); err != nil {
			return nil, err
		}
		out = append(out, iss)
	}
	return out, rows.Err()
}

func (s *pgStore) CreateShareTransfer(tr *ShareTransfer) error {
	_, err := s.db.Exec(
		`INSERT INTO share_transfers (id, property_id, sender_id, recipient_id, quantity, nonce, transaction_id, transferred_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		tr.ID, tr.PropertyID, tr.SenderID, tr.RecipientID, tr.Quantity, tr.Nonce, tr.TransactionID, tr.TransferredAt,
	)
	return err
}

func (s *pgStore) ListShareTransfers(propertyID string) ([]*ShareTransfer, error) {
	rows, err := s.db.Query(
		`SELECT id, property_id, sender_id, recipient_id, quantity, nonce, transaction_id, transferred_at FROM share_transfers WHERE property_id = $1 ORDER BY transferred_at`,
		propertyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ShareTransfer
	for rows.Next() {
		tr := &ShareTransfer{}
		if err := rows.Scan(&tr.ID, &tr.PropertyID, &tr.SenderID, &tr.RecipientID, &tr.Quantity, &tr.Nonce, &tr.TransactionID, &tr.TransferredAt); err != nil {
			return nil, err
		}
		out = append(out, tr)
	}
	return out, rows.Err()
}

// ---------- users / auth ----------

func (s *pgStore) CreateUser(u *User) error {
	_, err := s.db.Exec(
		`INSERT INTO users (id, email, password_hash, role, investor_id, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		u.ID, u.Email, u.PasswordHash, u.Role, u.InvestorID, u.CreatedAt,
	)
	return err
}

func (s *pgStore) GetUserByEmail(email string) (*User, error) {
	u := &User{}
	err := s.db.QueryRow(
		`SELECT id, email, password_hash, role, investor_id, created_at FROM users WHERE email = $1`,
		email,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.InvestorID, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *pgStore) GetUser(id string) (*User, error) {
	u := &User{}
	err := s.db.QueryRow(
		`SELECT id, email, password_hash, role, investor_id, created_at FROM users WHERE id = $1`,
		id,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.InvestorID, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// ---------- rental periods ----------

func (s *pgStore) CreateRentalPeriod(rp *RentalPeriod) error {
	_, err := s.db.Exec(
		`INSERT INTO rental_periods (id, property_id, start_time, end_time, gross_rent, expenses, net_rent, status, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		rp.ID, rp.PropertyID, rp.StartTime, rp.EndTime, rp.GrossRent, rp.Expenses, rp.NetRent, rp.Status, rp.CreatedAt,
	)
	return err
}

func (s *pgStore) GetRentalPeriod(id string) (*RentalPeriod, error) {
	rp := &RentalPeriod{}
	err := s.db.QueryRow(
		`SELECT id, property_id, start_time, end_time, gross_rent, expenses, net_rent, status, created_at FROM rental_periods WHERE id = $1`,
		id,
	).Scan(&rp.ID, &rp.PropertyID, &rp.StartTime, &rp.EndTime, &rp.GrossRent, &rp.Expenses, &rp.NetRent, &rp.Status, &rp.CreatedAt)
	if err != nil {
		return nil, err
	}
	return rp, nil
}

func (s *pgStore) ListRentalPeriods(propertyID string) ([]*RentalPeriod, error) {
	var rows *sql.Rows
	var err error
	if propertyID != "" {
		rows, err = s.db.Query(
			`SELECT id, property_id, start_time, end_time, gross_rent, expenses, net_rent, status, created_at FROM rental_periods WHERE property_id = $1 ORDER BY start_time`,
			propertyID,
		)
	} else {
		rows, err = s.db.Query(`SELECT id, property_id, start_time, end_time, gross_rent, expenses, net_rent, status, created_at FROM rental_periods ORDER BY start_time`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*RentalPeriod
	for rows.Next() {
		rp := &RentalPeriod{}
		if err := rows.Scan(&rp.ID, &rp.PropertyID, &rp.StartTime, &rp.EndTime, &rp.GrossRent, &rp.Expenses, &rp.NetRent, &rp.Status, &rp.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rp)
	}
	return out, rows.Err()
}

func (s *pgStore) UpdateRentalPeriodRent(id string, grossRent, expenses, netRent int64) error {
	_, err := s.db.Exec(`UPDATE rental_periods SET gross_rent = $1, expenses = $2, net_rent = $3 WHERE id = $4`, grossRent, expenses, netRent, id)
	return err
}

func (s *pgStore) SetRentalPeriodStatus(id, status string) error {
	_, err := s.db.Exec(`UPDATE rental_periods SET status = $1 WHERE id = $2`, status, id)
	return err
}

// ---------- expenses ----------

func (s *pgStore) CreateExpense(e *Expense) error {
	_, err := s.db.Exec(
		`INSERT INTO expenses (id, rental_period_id, description, amount, submitted_by, receipt_ref, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		e.ID, e.RentalPeriodID, e.Description, e.Amount, e.SubmittedBy, e.ReceiptRef, e.CreatedAt,
	)
	return err
}

func (s *pgStore) ListExpenses(rentalPeriodID string) ([]*Expense, error) {
	rows, err := s.db.Query(
		`SELECT id, rental_period_id, description, amount, submitted_by, receipt_ref, created_at FROM expenses WHERE rental_period_id = $1 ORDER BY created_at`,
		rentalPeriodID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Expense
	for rows.Next() {
		e := &Expense{}
		if err := rows.Scan(&e.ID, &e.RentalPeriodID, &e.Description, &e.Amount, &e.SubmittedBy, &e.ReceiptRef, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------- distributions / allocations ----------

func (s *pgStore) CreateDistribution(d *Distribution) error {
	_, err := s.db.Exec(
		`INSERT INTO distributions (id, rental_period_id, total_net_rent, total_share_days, computed_at, transaction_id)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		d.ID, d.RentalPeriodID, d.TotalNetRent, d.TotalShareDays, d.ComputedAt, d.TransactionID,
	)
	return err
}

func (s *pgStore) GetDistribution(id string) (*Distribution, error) {
	d := &Distribution{}
	err := s.db.QueryRow(
		`SELECT id, rental_period_id, total_net_rent, total_share_days, computed_at, transaction_id FROM distributions WHERE id = $1`,
		id,
	).Scan(&d.ID, &d.RentalPeriodID, &d.TotalNetRent, &d.TotalShareDays, &d.ComputedAt, &d.TransactionID)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (s *pgStore) ListDistributions(rentalPeriodID string) ([]*Distribution, error) {
	rows, err := s.db.Query(
		`SELECT id, rental_period_id, total_net_rent, total_share_days, computed_at, transaction_id FROM distributions WHERE rental_period_id = $1 ORDER BY computed_at`,
		rentalPeriodID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Distribution
	for rows.Next() {
		d := &Distribution{}
		if err := rows.Scan(&d.ID, &d.RentalPeriodID, &d.TotalNetRent, &d.TotalShareDays, &d.ComputedAt, &d.TransactionID); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *pgStore) CreateAllocation(a *Allocation) error {
	_, err := s.db.Exec(
		`INSERT INTO allocations (id, distribution_id, investor_id, share_days, amount_cents)
		 VALUES ($1, $2, $3, $4, $5)`,
		a.ID, a.DistributionID, a.InvestorID, a.ShareDays, a.AmountCents,
	)
	return err
}

func (s *pgStore) ListAllocations(distributionID string) ([]*Allocation, error) {
	rows, err := s.db.Query(
		`SELECT id, distribution_id, investor_id, share_days, amount_cents FROM allocations WHERE distribution_id = $1 ORDER BY investor_id`,
		distributionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Allocation
	for rows.Next() {
		a := &Allocation{}
		if err := rows.Scan(&a.ID, &a.DistributionID, &a.InvestorID, &a.ShareDays, &a.AmountCents); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ---------- lifecycle ----------

func (s *pgStore) Close() error {
	return s.db.Close()
}

var _ = hex.EncodeToString
var _ = strings.TrimSpace
var _ = time.Now
