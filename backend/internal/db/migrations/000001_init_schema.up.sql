-- Aurelia Initial Database Schema (PostgreSQL 16+)
-- Financial precision: all monetary values use NUMERIC(18, 4), shares & FX rates use NUMERIC(18, 6)

-- ============================================================================
-- 1. Auth & Security
-- ============================================================================

CREATE TABLE users (
    id                      UUID PRIMARY KEY,
    email                   VARCHAR(255) NOT NULL UNIQUE,
    password_hash           TEXT NOT NULL,
    display_name            VARCHAR(100) NOT NULL,
    base_currency           CHAR(3) NOT NULL DEFAULT 'TWD',
    timezone                VARCHAR(50) NOT NULL DEFAULT 'Asia/Taipei',
    totp_secret_enc         BYTEA,
    totp_secret_nonce       BYTEA,
    totp_enabled            BOOLEAN NOT NULL DEFAULT FALSE,
    recovery_codes_hash     TEXT[] NOT NULL DEFAULT '{}',
    gemini_api_key_enc      BYTEA,
    gemini_api_key_nonce    BYTEA,
    gemini_api_key_version  SMALLINT NOT NULL DEFAULT 1,
    gemini_preferred_model  VARCHAR(64) NOT NULL DEFAULT 'gemini-2.5-pro',
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE refresh_tokens (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id       UUID NOT NULL,
    token_hash      VARCHAR(64) NOT NULL UNIQUE,
    device_info     VARCHAR(255),
    ip_address      INET,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens(family_id);

CREATE TABLE audit_logs (
    id              UUID PRIMARY KEY,
    user_id         UUID REFERENCES users(id) ON DELETE SET NULL,
    action          VARCHAR(64) NOT NULL,
    ip_address      INET,
    user_agent      TEXT,
    metadata        JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_user_created ON audit_logs(user_id, created_at DESC);

-- ============================================================================
-- 2. Accounts, Categories, Tags, Recurring Rules & Transactions
-- ============================================================================

CREATE TABLE accounts (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            VARCHAR(100) NOT NULL,
    type            VARCHAR(20) NOT NULL CHECK (type IN ('CASH', 'BANK', 'CREDIT_CARD', 'BROKERAGE', 'LOAN')),
    currency        CHAR(3) NOT NULL DEFAULT 'TWD',
    initial_balance NUMERIC(18, 4) NOT NULL DEFAULT 0,
    is_archived     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_accounts_user_id ON accounts(user_id);

CREATE TABLE categories (
    id              UUID PRIMARY KEY,
    user_id         UUID REFERENCES users(id) ON DELETE CASCADE,
    name            VARCHAR(50) NOT NULL,
    type            VARCHAR(10) NOT NULL CHECK (type IN ('EXPENSE', 'INCOME')),
    icon            VARCHAR(50),
    color           VARCHAR(20),
    is_system       BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order      INT NOT NULL DEFAULT 0
);
CREATE INDEX idx_categories_user_id ON categories(user_id);

CREATE TABLE tags (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            VARCHAR(50) NOT NULL,
    color           VARCHAR(20),
    UNIQUE (user_id, name)
);

CREATE TABLE recurring_rules (
    id                   UUID PRIMARY KEY,
    user_id              UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id           UUID REFERENCES accounts(id) ON DELETE SET NULL,
    category_id          UUID REFERENCES categories(id) ON DELETE SET NULL,
    name                 VARCHAR(100) NOT NULL,
    amount               NUMERIC(18, 4) NOT NULL CHECK (amount >= 0),
    currency             CHAR(3) NOT NULL DEFAULT 'TWD',
    frequency            VARCHAR(15) NOT NULL CHECK (frequency IN ('MONTHLY', 'QUARTERLY', 'YEARLY')),
    billing_day          SMALLINT NOT NULL CHECK (billing_day BETWEEN 1 AND 31),
    start_date           DATE NOT NULL,
    end_date             DATE,
    is_loan              BOOLEAN NOT NULL DEFAULT FALSE,
    total_installments   INT,
    paid_installments    INT NOT NULL DEFAULT 0,
    principal_remaining  NUMERIC(18, 4),
    interest_rate        NUMERIC(6, 4),
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    last_generated_month CHAR(7),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_recurring_rules_user_active ON recurring_rules(user_id, is_active);

CREATE TABLE transactions (
    id                  UUID PRIMARY KEY,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id          UUID REFERENCES accounts(id) ON DELETE SET NULL,
    to_account_id       UUID REFERENCES accounts(id) ON DELETE SET NULL,
    category_id         UUID REFERENCES categories(id) ON DELETE SET NULL,
    recurring_rule_id   UUID REFERENCES recurring_rules(id) ON DELETE SET NULL,
    type                VARCHAR(10) NOT NULL CHECK (type IN ('EXPENSE', 'INCOME', 'TRANSFER')),
    amount              NUMERIC(18, 4) NOT NULL CHECK (amount >= 0),
    currency            CHAR(3) NOT NULL DEFAULT 'TWD',
    exchange_rate       NUMERIC(18, 6) NOT NULL DEFAULT 1.0,
    base_amount         NUMERIC(18, 4) NOT NULL,
    tx_date             DATE NOT NULL,
    note                TEXT,
    source              VARCHAR(20) NOT NULL DEFAULT 'MANUAL' CHECK (source IN ('MANUAL', 'RECURRING', 'IMPORT')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (type <> 'TRANSFER' OR (account_id IS NOT NULL AND to_account_id IS NOT NULL AND account_id <> to_account_id))
);
CREATE INDEX idx_tx_user_date ON transactions(user_id, tx_date DESC);
CREATE INDEX idx_tx_user_category_date ON transactions(user_id, category_id, tx_date);

CREATE TABLE transaction_tags (
    transaction_id  UUID NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    tag_id          UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (transaction_id, tag_id)
);
CREATE INDEX idx_tx_tags_tag_id ON transaction_tags(tag_id);

-- ============================================================================
-- 3. Income Profiles, Monthly Incomes & Budgets
-- ============================================================================

CREATE TABLE income_profiles (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            VARCHAR(100) NOT NULL,
    pay_type        VARCHAR(10) NOT NULL CHECK (pay_type IN ('MONTHLY', 'ANNUAL')),
    base_amount     NUMERIC(18, 4) NOT NULL CHECK (base_amount >= 0),
    annual_months   NUMERIC(4, 2) NOT NULL DEFAULT 12.0,
    pay_day         SMALLINT NOT NULL DEFAULT 5 CHECK (pay_day BETWEEN 1 AND 31),
    currency        CHAR(3) NOT NULL DEFAULT 'TWD',
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_income_profiles_user_id ON income_profiles(user_id);

CREATE TABLE monthly_incomes (
    id                  UUID PRIMARY KEY,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    income_profile_id   UUID REFERENCES income_profiles(id) ON DELETE SET NULL,
    year_month          CHAR(7) NOT NULL,
    expected_amount     NUMERIC(18, 4) NOT NULL,
    actual_amount       NUMERIC(18, 4) NOT NULL,
    adjustments         JSONB NOT NULL DEFAULT '[]'::jsonb,
    note                TEXT,
    is_overridden       BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, income_profile_id, year_month)
);

CREATE TABLE budgets (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category_id     UUID REFERENCES categories(id) ON DELETE CASCADE,
    amount          NUMERIC(18, 4) NOT NULL CHECK (amount > 0),
    currency        CHAR(3) NOT NULL DEFAULT 'TWD',
    alert_threshold SMALLINT NOT NULL DEFAULT 80 CHECK (alert_threshold BETWEEN 1 AND 100),
    UNIQUE (user_id, category_id)
);

-- ============================================================================
-- 4. Stock Portfolio & Market Data
-- ============================================================================

CREATE TABLE stock_securities (
    symbol          VARCHAR(20) PRIMARY KEY,
    market          VARCHAR(10) NOT NULL CHECK (market IN ('TW', 'US')),
    name            VARCHAR(150) NOT NULL,
    currency        CHAR(3) NOT NULL,
    sector          VARCHAR(100),
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE stock_transactions (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    symbol          VARCHAR(20) NOT NULL REFERENCES stock_securities(symbol),
    action          VARCHAR(20) NOT NULL CHECK (action IN ('BUY', 'SELL', 'DIVIDEND', 'STOCK_DIVIDEND', 'SPLIT')),
    shares          NUMERIC(18, 6) NOT NULL CHECK (shares >= 0),
    price           NUMERIC(18, 4) NOT NULL CHECK (price >= 0),
    fee             NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (fee >= 0),
    tax             NUMERIC(18, 4) NOT NULL DEFAULT 0 CHECK (tax >= 0),
    total_amount    NUMERIC(18, 4) NOT NULL,
    currency        CHAR(3) NOT NULL,
    tx_date         DATE NOT NULL,
    note            TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_stock_tx_user_symbol ON stock_transactions(user_id, symbol, tx_date);

CREATE TABLE stock_daily_prices (
    symbol          VARCHAR(20) NOT NULL REFERENCES stock_securities(symbol) ON DELETE CASCADE,
    trade_date      DATE NOT NULL,
    open_price      NUMERIC(18, 4),
    high_price      NUMERIC(18, 4),
    low_price       NUMERIC(18, 4),
    close_price     NUMERIC(18, 4) NOT NULL,
    prev_close      NUMERIC(18, 4),
    change_percent  NUMERIC(8, 4),
    volume          BIGINT,
    source          VARCHAR(30),
    fetched_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (symbol, trade_date)
);
CREATE INDEX idx_stock_prices_date ON stock_daily_prices(trade_date DESC);

CREATE TABLE stock_watchlist (
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    symbol          VARCHAR(20) NOT NULL REFERENCES stock_securities(symbol),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, symbol)
);

CREATE TABLE fx_rates (
    base_currency   CHAR(3) NOT NULL,
    quote_currency  CHAR(3) NOT NULL,
    rate_date       DATE NOT NULL,
    rate            NUMERIC(18, 6) NOT NULL CHECK (rate > 0),
    PRIMARY KEY (base_currency, quote_currency, rate_date)
);

-- ============================================================================
-- 5. Net Worth Snapshots, AI Conversations & Scheduler Job Runs
-- ============================================================================

CREATE TABLE net_worth_snapshots (
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    snapshot_date       DATE NOT NULL,
    base_currency       CHAR(3) NOT NULL,
    cash_total          NUMERIC(18, 4) NOT NULL DEFAULT 0,
    stock_market_value  NUMERIC(18, 4) NOT NULL DEFAULT 0,
    stock_cost_basis    NUMERIC(18, 4) NOT NULL DEFAULT 0,
    liabilities_total   NUMERIC(18, 4) NOT NULL DEFAULT 0,
    net_worth           NUMERIC(18, 4) NOT NULL,
    PRIMARY KEY (user_id, snapshot_date)
);

CREATE TABLE ai_conversations (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title           VARCHAR(200),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_ai_conv_user_updated ON ai_conversations(user_id, updated_at DESC);

CREATE TABLE ai_messages (
    id              UUID PRIMARY KEY,
    conversation_id UUID NOT NULL REFERENCES ai_conversations(id) ON DELETE CASCADE,
    role            VARCHAR(20) NOT NULL CHECK (role IN ('USER', 'ASSISTANT', 'TOOL')),
    content         TEXT NOT NULL,
    tool_calls      JSONB,
    token_usage     JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_ai_msg_conv ON ai_messages(conversation_id, created_at ASC);

CREATE TABLE job_runs (
    id              UUID PRIMARY KEY,
    job_name        VARCHAR(64) NOT NULL,
    status          VARCHAR(24) NOT NULL CHECK (status IN ('RUNNING', 'SUCCESS', 'SKIPPED_HOLIDAY', 'FAILED')),
    processed_count INT NOT NULL DEFAULT 0,
    error_message   TEXT,
    started_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at     TIMESTAMPTZ
);
CREATE INDEX idx_job_runs_name_started ON job_runs(job_name, started_at DESC);
