-- Extend transactions.source to allow 'TRIP_SPLIT' for settled personal trip share import
DO $$
DECLARE
    constraint_name TEXT;
BEGIN
    SELECT con.conname INTO constraint_name
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    WHERE rel.relname = 'transactions'
      AND con.contype = 'c'
      AND pg_get_constraintdef(con.oid) LIKE '%source%';
    IF constraint_name IS NOT NULL THEN
        EXECUTE format('ALTER TABLE transactions DROP CONSTRAINT %I', constraint_name);
    END IF;
END $$;

ALTER TABLE transactions
    ADD CONSTRAINT transactions_source_check
    CHECK (source IN ('MANUAL', 'RECURRING', 'IMPORT', 'TRIP_SPLIT'));

-- 1. Trips (Group Trip & Split-Bill History)
CREATE TABLE trips (
    id                    UUID PRIMARY KEY,
    user_id               UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title                 VARCHAR(120) NOT NULL,
    destination           VARCHAR(120) NOT NULL DEFAULT '',
    start_date            DATE,
    end_date              DATE,
    base_currency         CHAR(3) NOT NULL DEFAULT 'TWD',
    status                VARCHAR(16) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SETTLED')),
    settled_at            TIMESTAMPTZ,
    ledger_transaction_id UUID REFERENCES transactions(id) ON DELETE SET NULL,
    note                  TEXT NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_trips_user_status ON trips(user_id, status, created_at DESC);

-- 2. Trip Participants
CREATE TABLE trip_participants (
    id         UUID PRIMARY KEY,
    trip_id    UUID NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
    name       VARCHAR(80) NOT NULL,
    is_me      BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order SMALLINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (trip_id, name)
);
CREATE INDEX idx_trip_participants_trip ON trip_participants(trip_id, sort_order ASC, created_at ASC);

-- 3. Trip Expenses
CREATE TABLE trip_expenses (
    id            UUID PRIMARY KEY,
    trip_id       UUID NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
    title         VARCHAR(150) NOT NULL,
    amount        NUMERIC(18, 4) NOT NULL CHECK (amount > 0),
    currency      CHAR(3) NOT NULL DEFAULT 'TWD',
    exchange_rate NUMERIC(18, 6) NOT NULL DEFAULT 1.0 CHECK (exchange_rate > 0),
    base_amount   NUMERIC(18, 4) NOT NULL CHECK (base_amount > 0),
    payer_id      UUID NOT NULL REFERENCES trip_participants(id) ON DELETE RESTRICT,
    split_mode    VARCHAR(16) NOT NULL DEFAULT 'EQUAL' CHECK (split_mode IN ('EQUAL', 'EXACT')),
    tx_date       DATE NOT NULL,
    note          TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_trip_expenses_trip_date ON trip_expenses(trip_id, tx_date DESC, created_at DESC);

-- 4. Trip Expense Shares
CREATE TABLE trip_expense_shares (
    expense_id     UUID NOT NULL REFERENCES trip_expenses(id) ON DELETE CASCADE,
    participant_id UUID NOT NULL REFERENCES trip_participants(id) ON DELETE RESTRICT,
    share_amount   NUMERIC(18, 4) NOT NULL CHECK (share_amount >= 0),
    PRIMARY KEY (expense_id, participant_id)
);
CREATE INDEX idx_trip_expense_shares_participant ON trip_expense_shares(participant_id);

-- 5. Trip Settlements (Finalized Greedy Settlement Transfers)
CREATE TABLE trip_settlements (
    id                  UUID PRIMARY KEY,
    trip_id             UUID NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
    from_participant_id UUID NOT NULL REFERENCES trip_participants(id) ON DELETE RESTRICT,
    to_participant_id   UUID NOT NULL REFERENCES trip_participants(id) ON DELETE RESTRICT,
    amount              NUMERIC(18, 4) NOT NULL CHECK (amount > 0),
    currency            CHAR(3) NOT NULL DEFAULT 'TWD',
    is_paid             BOOLEAN NOT NULL DEFAULT FALSE,
    paid_at             TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (from_participant_id <> to_participant_id)
);
CREATE INDEX idx_trip_settlements_trip ON trip_settlements(trip_id, created_at ASC);
