ALTER TABLE ledger_entries
    ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users (id);

ALTER TABLE reward_events
    ADD CONSTRAINT reward_idempotency_key_not_blank
        CHECK (BTRIM(idempotency_key) <> '');

CREATE TABLE IF NOT EXISTS corporate_actions
(
    id                UUID PRIMARY KEY,
    action_type       VARCHAR(20)    NOT NULL,
    stock_symbol      VARCHAR(20)    NOT NULL
        REFERENCES stocks (symbol),
    target_symbol     VARCHAR(20)
        REFERENCES stocks (symbol),
    ratio_numerator   NUMERIC(18, 6) NOT NULL,
    ratio_denominator NUMERIC(18, 6) NOT NULL,
    effective_at      TIMESTAMPTZ    NOT NULL,
    metadata          JSONB,
    created_at        TIMESTAMPTZ    NOT NULL DEFAULT NOW(),

    CONSTRAINT corporate_action_type_check
        CHECK (action_type IN ('SPLIT', 'MERGER', 'DELISTING')),
    CONSTRAINT corporate_action_ratio_positive
        CHECK (
            ratio_numerator > 0
                AND ratio_denominator > 0
        ),
    CONSTRAINT corporate_action_target_check
        CHECK (
            (action_type = 'MERGER' AND target_symbol IS NOT NULL)
                OR
            (action_type IN ('SPLIT', 'DELISTING') AND target_symbol IS NULL)
        )
);

CREATE INDEX IF NOT EXISTS idx_corporate_actions_symbol_effective_at
    ON corporate_actions (stock_symbol, effective_at);

CREATE TABLE IF NOT EXISTS reward_adjustments
(
    id                     UUID PRIMARY KEY,
    reward_id              UUID           NOT NULL
        REFERENCES reward_events (id),
    user_id                UUID           NOT NULL
        REFERENCES users (id),
    original_stock_symbol  VARCHAR(20)    NOT NULL
        REFERENCES stocks (symbol),
    effective_stock_symbol VARCHAR(20)    NOT NULL
        REFERENCES stocks (symbol),
    original_quantity      NUMERIC(18, 6) NOT NULL,
    effective_quantity     NUMERIC(18, 6) NOT NULL,
    adjusted_at            TIMESTAMPTZ    NOT NULL,
    idempotency_key        VARCHAR(255)   NOT NULL,
    request_hash           VARCHAR(64)    NOT NULL,
    reason                 TEXT           NOT NULL,
    created_at             TIMESTAMPTZ    NOT NULL DEFAULT NOW(),

    CONSTRAINT reward_adjustments_original_quantity_positive
        CHECK (original_quantity > 0),
    CONSTRAINT reward_adjustments_effective_quantity_positive
        CHECK (effective_quantity > 0),
    CONSTRAINT reward_adjustments_reason_not_blank
        CHECK (BTRIM(reason) <> ''),
    CONSTRAINT reward_adjustments_idempotency_key_not_blank
        CHECK (BTRIM(idempotency_key) <> ''),
    CONSTRAINT reward_adjustments_idempotency_unique
        UNIQUE (idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_reward_adjustments_reward_id
    ON reward_adjustments (reward_id);

CREATE INDEX IF NOT EXISTS idx_reward_adjustments_user_date
    ON reward_adjustments (user_id, adjusted_at);

INSERT INTO ledger_accounts (code, name, account_type)
VALUES ('STOCK_INVENTORY_CAPITAL',
        'Stock Inventory Capitalized Cost',
        'ASSET'),
       ('STOCK_PURCHASE_CLEARING',
        'External Stock Purchase Clearing',
        'LIABILITY')
ON CONFLICT (code) DO NOTHING;
