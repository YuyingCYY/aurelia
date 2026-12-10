# 03. 資料庫設計 (Database Schema — PostgreSQL)

本文件定義 **Aurelia** 的 PostgreSQL 16+ 資料庫實體關聯圖（ER Diagram）與核心資料表 Schema。

> [!IMPORTANT]
> **金融數據精度規範**：
> 1. 所有金額、單價、匯率、手續費**嚴禁使用 `FLOAT` / `DOUBLE`**，一律採用 `NUMERIC(18, 4)`。
> 2. 股票股數（支援美股小數股數）採用 `NUMERIC(18, 6)`。
> 3. 所有時間戳記一律使用 `TIMESTAMPTZ`（UTC 儲存，前端依使用者時區顯示）。
> 4. 主鍵一律採用 `UUID` (`gen_random_uuid()` 或應用層生成 `UUIDv7` 以利索引排序)。

---

## 1. 實體關聯圖 (ER Diagram)

```mermaid
erDiagram
    users ||--o{ refresh_tokens : has
    users ||--o{ audit_logs : generates
    users ||--o{ accounts : owns
    users ||--o{ categories : defines
    users ||--o{ tags : defines
    users ||--o{ transactions : records
    users ||--o{ recurring_rules : configures
    users ||--o{ income_profiles : configures
    users ||--o{ monthly_incomes : tracks
    users ||--o{ budgets : sets
    users ||--o{ stock_transactions : executes
    users ||--o{ stock_watchlist : watches
    users ||--o{ net_worth_snapshots : archives
    users ||--o{ ai_conversations : chats

    transactions }o--|| accounts : paid_from
    transactions }o--o| categories : belongs_to
    transactions }o--o| recurring_rules : generated_by
    transactions ||--o{ transaction_tags : tagged_with
    tags ||--o{ transaction_tags : applied_to

    income_profiles ||--o{ monthly_incomes : templates

    stock_securities ||--o{ stock_transactions : traded_in
    stock_securities ||--o{ stock_daily_prices : priced_by
    stock_securities ||--o{ stock_watchlist : watched_in

    ai_conversations ||--o{ ai_messages : contains
```

---

## 2. 核心資料表詳細設計 (DDL)

### 2.1 使用者與資安模組 (`users`, `refresh_tokens`, `audit_logs`)

```sql
CREATE TABLE users (
    id                      UUID PRIMARY KEY,
    email                   VARCHAR(255) NOT NULL UNIQUE,
    password_hash           TEXT NOT NULL,                          -- Argon2id hash
    display_name            VARCHAR(100) NOT NULL,
    base_currency           CHAR(3) NOT NULL DEFAULT 'TWD',         -- 主幣別 (TWD, USD...)
    timezone                VARCHAR(50) NOT NULL DEFAULT 'Asia/Taipei',
    totp_secret_enc         BYTEA,                                  -- AES-256-GCM 加密之 2FA Secret
    totp_enabled            BOOLEAN NOT NULL DEFAULT FALSE,
    gemini_api_key_enc      BYTEA,                                  -- AES-256-GCM 加密之 Gemini API Key
    gemini_api_key_nonce    BYTEA,
    gemini_preferred_model  VARCHAR(64) DEFAULT 'gemini-2.5-pro',
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE refresh_tokens (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash      VARCHAR(64) NOT NULL UNIQUE,                    -- SHA-256 hash of refresh token
    device_info     VARCHAR(255),
    ip_address      INET,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);

CREATE TABLE audit_logs (
    id              UUID PRIMARY KEY,
    user_id         UUID REFERENCES users(id) ON DELETE SET NULL,
    action          VARCHAR(64) NOT NULL,                           -- LOGIN_SUCCESS, LOGIN_FAIL, API_KEY_UPDATED...
    ip_address      INET,
    user_agent      TEXT,
    metadata        JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_user_created ON audit_logs(user_id, created_at DESC);
```

---

### 2.2 帳戶、類別與每日花費模組 (`accounts`, `categories`, `tags`, `transactions`)

```sql
CREATE TABLE accounts (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            VARCHAR(100) NOT NULL,                          -- 例：玉山活存、現金、台新信用卡
    type            VARCHAR(20) NOT NULL CHECK (type IN ('CASH', 'BANK', 'CREDIT_CARD', 'BROKERAGE', 'LOAN')),
    currency        CHAR(3) NOT NULL DEFAULT 'TWD',
    initial_balance NUMERIC(18, 4) NOT NULL DEFAULT 0,
    is_archived     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE categories (
    id              UUID PRIMARY KEY,
    user_id         UUID REFERENCES users(id) ON DELETE CASCADE,    -- NULL 代表系統預設類別
    name            VARCHAR(50) NOT NULL,
    type            VARCHAR(10) NOT NULL CHECK (type IN ('EXPENSE', 'INCOME')),
    icon            VARCHAR(50),
    color           VARCHAR(20),
    is_system       BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order      INT NOT NULL DEFAULT 0
);

CREATE TABLE tags (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            VARCHAR(50) NOT NULL,
    color           VARCHAR(20),
    UNIQUE (user_id, name)
);

CREATE TABLE transactions (
    id                  UUID PRIMARY KEY,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id          UUID REFERENCES accounts(id) ON DELETE SET NULL,
    category_id         UUID REFERENCES categories(id) ON DELETE SET NULL,
    recurring_rule_id   UUID REFERENCES recurring_rules(id) ON DELETE SET NULL,
    type                VARCHAR(10) NOT NULL CHECK (type IN ('EXPENSE', 'INCOME', 'TRANSFER')),
    amount              NUMERIC(18, 4) NOT NULL CHECK (amount >= 0),
    currency            CHAR(3) NOT NULL DEFAULT 'TWD',
    exchange_rate       NUMERIC(18, 6) NOT NULL DEFAULT 1.0,        -- 轉換為主幣別之當下匯率
    base_amount         NUMERIC(18, 4) NOT NULL,                    -- amount * exchange_rate (便於快速聚合統計)
    tx_date             DATE NOT NULL,                              -- 交易日期（利於年月與區間篩選）
    note                TEXT,
    source              VARCHAR(20) NOT NULL DEFAULT 'MANUAL',      -- MANUAL, RECURRING, IMPORT
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_tx_user_date ON transactions(user_id, tx_date DESC);
CREATE INDEX idx_tx_user_category_date ON transactions(user_id, category_id, tx_date);

CREATE TABLE transaction_tags (
    transaction_id  UUID NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    tag_id          UUID NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (transaction_id, tag_id)
);
CREATE INDEX idx_tx_tags_tag_id ON transaction_tags(tag_id);
```

---

### 2.3 固定開銷與彈性收入模組 (`recurring_rules`, `income_profiles`, `monthly_incomes`, `budgets`)

```sql
CREATE TABLE recurring_rules (
    id                  UUID PRIMARY KEY,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id          UUID REFERENCES accounts(id) ON DELETE SET NULL,
    category_id         UUID REFERENCES categories(id) ON DELETE SET NULL,
    name                VARCHAR(100) NOT NULL,                      -- 例：車貸、房貸、Netflix
    amount              NUMERIC(18, 4) NOT NULL,
    currency            CHAR(3) NOT NULL DEFAULT 'TWD',
    frequency           VARCHAR(15) NOT NULL CHECK (frequency IN ('MONTHLY', 'QUARTERLY', 'YEARLY')),
    billing_day         SMALLINT NOT NULL CHECK (billing_day BETWEEN 1 AND 31),
    start_date          DATE NOT NULL,
    end_date            DATE,                                       -- NULL 表示無期限訂閱
    -- 貸款專用選填欄位
    is_loan             BOOLEAN NOT NULL DEFAULT FALSE,
    total_installments  INT,                                        -- 總期數 (如 60 期)
    paid_installments   INT DEFAULT 0,
    principal_remaining NUMERIC(18, 4),                             -- 剩餘本金
    interest_rate       NUMERIC(6, 4),                              -- 年利率 (如 2.1500%)
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    last_generated_month CHAR(7),                                   -- 'YYYY-MM' 防止重複自動入帳
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE income_profiles (
    id                  UUID PRIMARY KEY,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name                VARCHAR(100) NOT NULL,                      -- 例：本業薪資
    pay_type            VARCHAR(10) NOT NULL CHECK (pay_type IN ('MONTHLY', 'ANNUAL')),
    base_amount         NUMERIC(18, 4) NOT NULL,                    -- 月薪金額 或 年薪總額
    annual_months       NUMERIC(4, 2) DEFAULT 12.0,                 -- 年薪制拆算月數 (如 14.0)
    pay_day             SMALLINT NOT NULL DEFAULT 5 CHECK (pay_day BETWEEN 1 AND 31),
    currency            CHAR(3) NOT NULL DEFAULT 'TWD',
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 每月實際收入紀錄（支援覆寫當月加班、請假扣薪、獎金）
CREATE TABLE monthly_incomes (
    id                  UUID PRIMARY KEY,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    income_profile_id   UUID REFERENCES income_profiles(id) ON DELETE SET NULL,
    year_month          CHAR(7) NOT NULL,                           -- 'YYYY-MM'
    expected_amount     NUMERIC(18, 4) NOT NULL,                    -- 系統預設推算值
    actual_amount       NUMERIC(18, 4) NOT NULL,                    -- 使用者最終實領金額
    adjustments         JSONB NOT NULL DEFAULT '[]'::jsonb,         -- [{"label": "加班費", "amount": 4200}, {"label": "事假", "amount": -2100}]
    note                TEXT,
    is_overridden       BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, income_profile_id, year_month)
);

CREATE TABLE budgets (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category_id     UUID REFERENCES categories(id) ON DELETE CASCADE, -- NULL 代表每月總花費預算
    amount          NUMERIC(18, 4) NOT NULL,
    currency        CHAR(3) NOT NULL DEFAULT 'TWD',
    alert_threshold SMALLINT NOT NULL DEFAULT 80,                   -- 達 80% 發出預警
    UNIQUE (user_id, category_id)
);
```

---

### 2.4 股票投資組合與市場報價模組 (`stock_securities`, `stock_transactions`, `stock_daily_prices`, `fx_rates`)

```sql
-- 全域股票主檔（所有使用者共用，避免重複抓取）
CREATE TABLE stock_securities (
    symbol          VARCHAR(20) PRIMARY KEY,                        -- 如 '2330.TW', '0050.TW', 'AAPL', 'NVDA'
    market          VARCHAR(10) NOT NULL CHECK (market IN ('TW', 'US')),
    name            VARCHAR(150) NOT NULL,                          -- 如 '台積電', 'NVIDIA Corporation'
    currency        CHAR(3) NOT NULL,                               -- 'TWD' or 'USD'
    sector          VARCHAR(100),                                   -- 產業別 (供 AI 檢視集中度)
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE stock_transactions (
    id              UUID PRIMARY KEY,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    symbol          VARCHAR(20) NOT NULL REFERENCES stock_securities(symbol),
    action          VARCHAR(20) NOT NULL CHECK (action IN ('BUY', 'SELL', 'DIVIDEND', 'STOCK_DIVIDEND', 'SPLIT')),
    shares          NUMERIC(18, 6) NOT NULL,                        -- 股數（零股與美股小數支援）
    price           NUMERIC(18, 4) NOT NULL,                        -- 單價
    fee             NUMERIC(18, 4) NOT NULL DEFAULT 0,              -- 手續費
    tax             NUMERIC(18, 4) NOT NULL DEFAULT 0,              -- 證交稅
    total_amount    NUMERIC(18, 4) NOT NULL,                        -- 總花費或總入帳金額
    currency        CHAR(3) NOT NULL,
    tx_date         DATE NOT NULL,
    note            TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_stock_tx_user_symbol ON stock_transactions(user_id, symbol, tx_date);

-- 每日收盤價歷史表（由排程寫入）
CREATE TABLE stock_daily_prices (
    symbol          VARCHAR(20) NOT NULL REFERENCES stock_securities(symbol) ON DELETE CASCADE,
    trade_date      DATE NOT NULL,
    open_price      NUMERIC(18, 4),
    high_price      NUMERIC(18, 4),
    low_price       NUMERIC(18, 4),
    close_price     NUMERIC(18, 4) NOT NULL,
    prev_close      NUMERIC(18, 4),
    change_percent  NUMERIC(8, 4),                                  -- 當日漲跌幅 (%)
    volume          BIGINT,
    source          VARCHAR(30),                                    -- 'TWSE', 'TPEX', 'YAHOO', 'FINNHUB'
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

-- 每日匯率表
CREATE TABLE fx_rates (
    base_currency   CHAR(3) NOT NULL,                               -- 如 'USD'
    quote_currency  CHAR(3) NOT NULL,                               -- 如 'TWD'
    rate_date       DATE NOT NULL,
    rate            NUMERIC(18, 6) NOT NULL,
    PRIMARY KEY (base_currency, quote_currency, rate_date)
);
```

---

### 2.5 資產快照與 AI 對話模組 (`net_worth_snapshots`, `ai_conversations`, `ai_messages`)

```sql
CREATE TABLE net_worth_snapshots (
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    snapshot_date       DATE NOT NULL,
    base_currency       CHAR(3) NOT NULL,
    cash_total          NUMERIC(18, 4) NOT NULL DEFAULT 0,
    stock_market_value  NUMERIC(18, 4) NOT NULL DEFAULT 0,
    stock_cost_basis    NUMERIC(18, 4) NOT NULL DEFAULT 0,
    liabilities_total   NUMERIC(18, 4) NOT NULL DEFAULT 0,          -- 貸款剩餘本金總和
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

CREATE TABLE ai_messages (
    id              UUID PRIMARY KEY,
    conversation_id UUID NOT NULL REFERENCES ai_conversations(id) ON DELETE CASCADE,
    role            VARCHAR(20) NOT NULL CHECK (role IN ('USER', 'ASSISTANT', 'TOOL')),
    content         TEXT NOT NULL,
    tool_calls      JSONB,                                          -- 記錄呼叫了哪些 Skill 與參數
    token_usage     JSONB,                                          -- {"prompt_tokens": 500, "output_tokens": 320}
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_ai_msg_conv ON ai_messages(conversation_id, created_at ASC);
```


---

### 7. 財務目標追蹤 (Financial Goals — Phase 4 PR 4.2)

```sql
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
```


### 2.23 `notification_channels` (Phase 4 外部預警推播渠道表)
- 儲存使用者綁定的 Discord Webhook、Telegram Bot 或 Email SMTP 設定；敏感憑證（Webhook URL、Bot Token、SMTP 密碼）一律以 AES-256-GCM 加密並綁定 `user_id:notification_channel:<id>` AAD，API 回傳時僅提供遮罩後目標。
```sql
CREATE TABLE notification_channels (
    id             UUID PRIMARY KEY,
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    channel_type   VARCHAR(24) NOT NULL CHECK (channel_type IN ('DISCORD_WEBHOOK', 'TELEGRAM_BOT', 'EMAIL')),
    name           VARCHAR(100) NOT NULL,
    config_enc     BYTEA NOT NULL,
    config_nonce   BYTEA NOT NULL,
    key_version    SMALLINT NOT NULL DEFAULT 1,
    enabled_events TEXT[] NOT NULL DEFAULT ARRAY['BUDGET_ALERT', 'LOAN_PAYOFF', 'JOB_FAILURE']::TEXT[],
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    last_sent_at   TIMESTAMPTZ,
    last_error     TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```


### 2.24 Phase 5 旅遊與多人分帳資料表 (`trips`, `trip_participants`, `trip_expenses`, `trip_expense_shares`, `trip_settlements`)
- 獨立記錄群組旅遊與多人代墊分帳歷史，不汙染個人日常花費統計；結算完成後可選擇將個人真實分攤金額 (`my_share`) 一鍵入帳至 `transactions`（`source = 'TRIP_SPLIT'`）並由 `trips.ledger_transaction_id` 關聯。
```sql
-- transactions.source 擴充支援 'TRIP_SPLIT'
-- trips: 旅程主檔 (id, user_id, title, destination, start_date, end_date, base_currency, status, settled_at, ledger_transaction_id, note)
-- trip_participants: 該趟旅伴名單 (id, trip_id, name, is_me, sort_order)
-- trip_expenses: 每筆消費與代墊付款人 (id, trip_id, title, amount, currency, exchange_rate, base_amount, payer_id, split_mode, tx_date, note)
-- trip_expense_shares: 每筆消費之各旅伴實際分攤金額 (expense_id, participant_id, share_amount)
-- trip_settlements: 最終貪婪結算轉帳清單與收款追蹤 (id, trip_id, from_participant_id, to_participant_id, amount, currency, is_paid, paid_at)
```
