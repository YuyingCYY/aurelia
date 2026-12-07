-- Financial Goals & Emergency Fund Tracker (Phase 4 PR 4.2)

CREATE TABLE financial_goals (
    id                UUID PRIMARY KEY,
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name              VARCHAR(120) NOT NULL,
    category          VARCHAR(40) NOT NULL DEFAULT 'SAVINGS'
                      CHECK (category IN ('EMERGENCY_FUND', 'SAVINGS', 'HOUSE', 'RETIREMENT', 'TRAVEL', 'OTHER')),
    target_amount     NUMERIC(18, 4) NOT NULL CHECK (target_amount > 0),
    current_amount    NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (current_amount >= 0),
    linked_account_id UUID REFERENCES accounts(id) ON DELETE SET NULL,
    currency          CHAR(3) NOT NULL DEFAULT 'TWD',
    target_date       DATE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_financial_goals_user_id ON financial_goals(user_id, created_at ASC);
