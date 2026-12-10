-- ============================================================================
-- Trips & Split-Bill Queries (Tenant-isolated by user_id)
-- ============================================================================

-- name: ListTripsByUser :many
SELECT id, user_id, title, destination, start_date, end_date, base_currency,
       status, settled_at, ledger_transaction_id, note, created_at, updated_at
FROM trips
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: GetTripByUserAndID :one
SELECT id, user_id, title, destination, start_date, end_date, base_currency,
       status, settled_at, ledger_transaction_id, note, created_at, updated_at
FROM trips
WHERE id = $1 AND user_id = $2;

-- name: CreateTrip :one
INSERT INTO trips (
    id, user_id, title, destination, start_date, end_date, base_currency, note
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, user_id, title, destination, start_date, end_date, base_currency,
          status, settled_at, ledger_transaction_id, note, created_at, updated_at;

-- name: UpdateTripByUserAndID :one
UPDATE trips
SET title = $3,
    destination = $4,
    start_date = $5,
    end_date = $6,
    note = $7,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, title, destination, start_date, end_date, base_currency,
          status, settled_at, ledger_transaction_id, note, created_at, updated_at;

-- name: MarkTripSettled :one
UPDATE trips
SET status = 'SETTLED',
    settled_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, title, destination, start_date, end_date, base_currency,
          status, settled_at, ledger_transaction_id, note, created_at, updated_at;

-- name: ReopenTrip :one
UPDATE trips
SET status = 'ACTIVE',
    settled_at = NULL,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, title, destination, start_date, end_date, base_currency,
          status, settled_at, ledger_transaction_id, note, created_at, updated_at;

-- name: LinkTripLedgerTransaction :exec
UPDATE trips
SET ledger_transaction_id = $3,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2;

-- name: DeleteTripByUserAndID :execrows
DELETE FROM trips
WHERE id = $1 AND user_id = $2;

-- ============================================================================
-- Trip Participants
-- ============================================================================

-- name: ListTripParticipants :many
SELECT id, trip_id, name, is_me, sort_order, created_at
FROM trip_participants
WHERE trip_id = $1
ORDER BY sort_order ASC, created_at ASC;

-- name: CreateTripParticipant :one
INSERT INTO trip_participants (id, trip_id, name, is_me, sort_order)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, trip_id, name, is_me, sort_order, created_at;

-- name: ClearTripParticipantIsMe :exec
UPDATE trip_participants
SET is_me = FALSE
WHERE trip_id = $1;

-- name: CountParticipantExpenseRefs :one
SELECT (
    (SELECT COUNT(*) FROM trip_expenses te WHERE te.trip_id = $1 AND te.payer_id = $2) +
    (SELECT COUNT(*) FROM trip_expense_shares s JOIN trip_expenses e ON e.id = s.expense_id WHERE e.trip_id = $1 AND s.participant_id = $2)
)::bigint AS ref_count;

-- name: DeleteTripParticipant :execrows
DELETE FROM trip_participants
WHERE id = $1 AND trip_id = $2;

-- ============================================================================
-- Trip Expenses & Shares
-- ============================================================================

-- name: ListTripExpenses :many
SELECT id, trip_id, title, amount, currency, exchange_rate, base_amount,
       payer_id, split_mode, tx_date, note, created_at
FROM trip_expenses
WHERE trip_id = $1
ORDER BY tx_date DESC, created_at DESC;

-- name: CreateTripExpense :one
INSERT INTO trip_expenses (
    id, trip_id, title, amount, currency, exchange_rate, base_amount,
    payer_id, split_mode, tx_date, note
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING id, trip_id, title, amount, currency, exchange_rate, base_amount,
          payer_id, split_mode, tx_date, note, created_at;

-- name: DeleteTripExpense :execrows
DELETE FROM trip_expenses
WHERE id = $1 AND trip_id = $2;

-- name: CreateTripExpenseShare :exec
INSERT INTO trip_expense_shares (expense_id, participant_id, share_amount)
VALUES ($1, $2, $3);

-- name: ListTripExpenseSharesByTrip :many
SELECT s.expense_id, s.participant_id, s.share_amount
FROM trip_expense_shares s
JOIN trip_expenses e ON e.id = s.expense_id
WHERE e.trip_id = $1;

-- ============================================================================
-- Trip Settlements
-- ============================================================================

-- name: ListTripSettlements :many
SELECT id, trip_id, from_participant_id, to_participant_id, amount, currency, is_paid, paid_at, created_at
FROM trip_settlements
WHERE trip_id = $1
ORDER BY created_at ASC;

-- name: DeleteTripSettlements :exec
DELETE FROM trip_settlements
WHERE trip_id = $1;

-- name: CreateTripSettlement :one
INSERT INTO trip_settlements (
    id, trip_id, from_participant_id, to_participant_id, amount, currency
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING id, trip_id, from_participant_id, to_participant_id, amount, currency, is_paid, paid_at, created_at;

-- name: UpdateTripSettlementPaid :one
UPDATE trip_settlements
SET is_paid = $3,
    paid_at = CASE WHEN $3 THEN NOW() ELSE NULL END
WHERE id = $1 AND trip_id = $2
RETURNING id, trip_id, from_participant_id, to_participant_id, amount, currency, is_paid, paid_at, created_at;
