-- FairRate off-chain application data schema (PostgreSQL).
-- Personal and descriptive data remains off-chain; the blockchain ledger (SQLite per validator)
-- holds only ownership-critical state: blocks, transactions, balances, properties.

CREATE TABLE IF NOT EXISTS users (
    id           VARCHAR(64) PRIMARY KEY,
    email        VARCHAR(255) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    role         VARCHAR(32) NOT NULL CHECK (role IN ('investor','administrator','property_manager','validator')),
    investor_id  VARCHAR(64),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS investors (
    id        VARCHAR(64) PRIMARY KEY,
    email     VARCHAR(255) NOT NULL UNIQUE,
    name      VARCHAR(255) NOT NULL,
    public_key VARCHAR(128), -- hex ed25519 public key
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS administrators (
    id        VARCHAR(64) PRIMARY KEY,
    email     VARCHAR(255) NOT NULL UNIQUE,
    name      VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS properties (
    id               VARCHAR(64) PRIMARY KEY,
    name             VARCHAR(255) NOT NULL,
    address          TEXT NOT NULL,
    authorized_supply BIGINT NOT NULL CHECK (authorized_supply > 0),
    issued_supply    BIGINT NOT NULL DEFAULT 0 CHECK (issued_supply >= 0),
    active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    owner_admin_id   VARCHAR(64) NOT NULL
);

CREATE TABLE IF NOT EXISTS share_issuances (
    id           VARCHAR(64) PRIMARY KEY,
    property_id  VARCHAR(64) NOT NULL REFERENCES properties(id),
    investor_id  VARCHAR(64) NOT NULL REFERENCES investors(id),
    quantity     BIGINT NOT NULL CHECK (quantity > 0),
    transaction_id VARCHAR(64), -- on-chain tx id
    issued_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS share_transfers (
    id            VARCHAR(64) PRIMARY KEY,
    property_id   VARCHAR(64) NOT NULL REFERENCES properties(id),
    sender_id     VARCHAR(64) NOT NULL REFERENCES investors(id),
    recipient_id  VARCHAR(64) NOT NULL REFERENCES investors(id),
    quantity      BIGINT NOT NULL CHECK (quantity > 0),
    nonce         BIGINT NOT NULL,
    transaction_id VARCHAR(64), -- on-chain tx id
    transferred_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS rental_periods (
    id          VARCHAR(64) PRIMARY KEY,
    property_id VARCHAR(64) NOT NULL REFERENCES properties(id),
    start_time  BIGINT NOT NULL, -- unix seconds
    end_time    BIGINT NOT NULL,
    gross_rent  BIGINT NOT NULL DEFAULT 0, -- cents
    expenses    BIGINT NOT NULL DEFAULT 0, -- cents
    net_rent    BIGINT NOT NULL DEFAULT 0, -- cents
    status      VARCHAR(32) NOT NULL DEFAULT 'open' CHECK (status IN ('open','distributed','closed')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS expenses (
    id            VARCHAR(64) PRIMARY KEY,
    rental_period_id VARCHAR(64) NOT NULL REFERENCES rental_periods(id),
    description   VARCHAR(255) NOT NULL,
    amount        BIGINT NOT NULL CHECK (amount >= 0), -- cents
    submitted_by  VARCHAR(64) NOT NULL,
    receipt_ref   VARCHAR(255), -- off-chain document reference
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS distributions (
    id             VARCHAR(64) PRIMARY KEY,
    rental_period_id VARCHAR(64) NOT NULL REFERENCES rental_periods(id),
    total_net_rent BIGINT NOT NULL, -- cents
    total_share_days DOUBLE PRECISION NOT NULL,
    computed_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    transaction_id VARCHAR(64) -- on-chain distribution tx id
);

CREATE TABLE IF NOT EXISTS allocations (
    id             VARCHAR(64) PRIMARY KEY,
    distribution_id VARCHAR(64) NOT NULL REFERENCES distributions(id),
    investor_id    VARCHAR(64) NOT NULL REFERENCES investors(id),
    share_days     DOUBLE PRECISION NOT NULL,
    amount_cents   BIGINT NOT NULL CHECK (amount_cents >= 0)
);

CREATE INDEX IF NOT EXISTS idx_share_issuances_property ON share_issuances(property_id);
CREATE INDEX IF NOT EXISTS idx_share_issuances_investor ON share_issuances(investor_id);
CREATE INDEX IF NOT EXISTS idx_share_transfers_property ON share_transfers(property_id);
CREATE INDEX IF NOT EXISTS idx_share_transfers_sender ON share_transfers(sender_id);
CREATE INDEX IF NOT EXISTS idx_share_transfers_recipient ON share_transfers(recipient_id);
CREATE INDEX IF NOT EXISTS idx_rental_periods_property ON rental_periods(property_id);
CREATE INDEX IF NOT EXISTS idx_expenses_period ON expenses(rental_period_id);
CREATE INDEX IF NOT EXISTS idx_allocations_distribution ON allocations(distribution_id);
CREATE INDEX IF NOT EXISTS idx_allocations_investor ON allocations(investor_id);
