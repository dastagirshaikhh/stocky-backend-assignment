-- Stocky Backend Assignment
-- Initial database schema

CREATE TABLE users
(
    id         UUID PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE stocks
(
    symbol     VARCHAR(20) PRIMARY KEY,
    name       VARCHAR(255) NOT NULL,
    status     VARCHAR(20)  NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT stocks_status_check
        CHECK (status IN ('ACTIVE', 'SUSPENDED', 'DELISTED'))
);

CREATE TABLE stock_prices
(
    id           UUID PRIMARY KEY,
    stock_symbol VARCHAR(20)    NOT NULL
        REFERENCES stocks (symbol),

    price        NUMERIC(18, 4) NOT NULL,
    price_time   TIMESTAMPTZ    NOT NULL,
    fetched_at   TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    is_stale     BOOLEAN        NOT NULL DEFAULT FALSE,

    CONSTRAINT stock_price_positive
        CHECK (price > 0)
);

CREATE INDEX idx_stock_prices_symbol_time
    ON stock_prices (stock_symbol, price_time DESC);

CREATE UNIQUE INDEX idx_stock_prices_symbol_price_time
    ON stock_prices (stock_symbol, price_time);

CREATE TABLE reward_events
(
    id              UUID PRIMARY KEY,
    user_id         UUID           NOT NULL
        REFERENCES users (id),

    stock_symbol    VARCHAR(20)    NOT NULL
        REFERENCES stocks (symbol),

    quantity        NUMERIC(18, 6) NOT NULL,
    rewarded_at     TIMESTAMPTZ    NOT NULL,
    idempotency_key VARCHAR(255)   NOT NULL,
    request_hash    VARCHAR(64)    NOT NULL,
    created_at      TIMESTAMPTZ    NOT NULL DEFAULT NOW(),

    CONSTRAINT reward_quantity_positive
        CHECK (quantity > 0),

    CONSTRAINT reward_idempotency_unique
        UNIQUE (idempotency_key)
);

CREATE INDEX idx_reward_events_user_date
    ON reward_events (user_id, rewarded_at);

CREATE INDEX idx_reward_events_stock
    ON reward_events (stock_symbol);

CREATE TABLE ledger_transactions
(
    id             UUID PRIMARY KEY,
    reference_type VARCHAR(50) NOT NULL,
    reference_id   UUID        NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT ledger_reference_unique
        UNIQUE (reference_type, reference_id)
);

CREATE TABLE ledger_accounts
(
    code         VARCHAR(100) PRIMARY KEY,
    name         VARCHAR(255) NOT NULL,
    account_type VARCHAR(50)  NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT ledger_account_type_check
        CHECK (
            account_type IN (
                             'ASSET',
                             'EXPENSE',
                             'LIABILITY',
                             'EQUITY',
                             'REVENUE'
                )
            )
);

CREATE TABLE ledger_entries
(
    id             UUID PRIMARY KEY,

    transaction_id UUID         NOT NULL
        REFERENCES ledger_transactions (id)
            ON DELETE CASCADE,

    account        VARCHAR(100) NOT NULL
        REFERENCES ledger_accounts (code),

    entry_type     VARCHAR(10)  NOT NULL,

    stock_symbol   VARCHAR(20)
        REFERENCES stocks (symbol),

    quantity       NUMERIC(18, 6),
    inr_amount     NUMERIC(18, 4),

    metadata       JSONB,

    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT ledger_entry_type_check
        CHECK (entry_type IN ('DEBIT', 'CREDIT')),

    CONSTRAINT ledger_entry_value_check
        CHECK (
            (quantity IS NOT NULL AND quantity > 0)
                OR
            (inr_amount IS NOT NULL AND inr_amount > 0)
            ),

    CONSTRAINT ledger_entry_single_value_check
        CHECK (
            NOT (
                quantity IS NOT NULL
                    AND inr_amount IS NOT NULL
                )
            )
);

CREATE INDEX idx_ledger_entries_transaction
    ON ledger_entries (transaction_id);

CREATE INDEX idx_ledger_entries_account
    ON ledger_entries (account);

CREATE INDEX idx_ledger_entries_stock
    ON ledger_entries (stock_symbol);