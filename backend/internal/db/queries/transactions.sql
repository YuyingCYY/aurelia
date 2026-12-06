-- ============================================================================
-- Transactions CRUD, Transfers & Multi-Dimensional Filtering
-- ============================================================================

-- name: CreateTransaction :one
INSERT INTO transactions (
    id, user_id, account_id, to_account_id, category_id,
    type, amount, currency, exchange_rate, base_amount,
    tx_date, note, source
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING id, user_id, account_id, to_account_id, category_id, recurring_rule_id,
          type, amount, currency, exchange_rate, base_amount,
          tx_date, note, source, created_at, updated_at;

-- name: GetTransactionByUserAndID :one
SELECT id, user_id, account_id, to_account_id, category_id, recurring_rule_id,
       type, amount, currency, exchange_rate, base_amount,
       tx_date, note, source, created_at, updated_at
FROM transactions
WHERE id = $1 AND user_id = $2;

-- name: UpdateTransactionByUserAndID :one
UPDATE transactions
SET account_id = $3,
    to_account_id = $4,
    category_id = $5,
    type = $6,
    amount = $7,
    currency = $8,
    exchange_rate = $9,
    base_amount = $10,
    tx_date = $11,
    note = $12,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, account_id, to_account_id, category_id, recurring_rule_id,
          type, amount, currency, exchange_rate, base_amount,
          tx_date, note, source, created_at, updated_at;

-- name: DeleteTransactionByUserAndID :execrows
DELETE FROM transactions
WHERE id = $1 AND user_id = $2;

-- name: ClearTransactionTags :exec
DELETE FROM transaction_tags
WHERE transaction_id = $1;

-- name: AttachTransactionTag :exec
INSERT INTO transaction_tags (transaction_id, tag_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListTagsByTransactionIDs :many
SELECT tt.transaction_id, tg.id, tg.name, tg.color
FROM transaction_tags tt
JOIN tags tg ON tg.id = tt.tag_id
WHERE tt.transaction_id = ANY($1::uuid[])
  AND tg.user_id = $2
ORDER BY tg.name ASC;

-- name: CountOwnedTags :one
SELECT COUNT(*)::bigint
FROM tags
WHERE user_id = $1 AND id = ANY($2::uuid[]);

-- name: GetCategoryByUserAndID :one
SELECT id, type
FROM categories
WHERE id = $1 AND user_id = $2;

-- name: ListTransactionsFiltered :many
SELECT
    t.id, t.user_id, t.account_id, t.to_account_id, t.category_id, t.recurring_rule_id,
    t.type, t.amount, t.currency, t.exchange_rate, t.base_amount,
    t.tx_date, t.note, t.source, t.created_at, t.updated_at
FROM transactions t
WHERE t.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(start_date)::date IS NULL OR t.tx_date >= sqlc.narg(start_date)::date)
  AND (sqlc.narg(end_date)::date IS NULL OR t.tx_date <= sqlc.narg(end_date)::date)
  AND (sqlc.arg(tx_type)::text = '' OR t.type = sqlc.arg(tx_type)::text)
  AND (sqlc.narg(account_id)::uuid IS NULL OR t.account_id = sqlc.narg(account_id)::uuid OR t.to_account_id = sqlc.narg(account_id)::uuid)
  AND (sqlc.narg(category_id)::uuid IS NULL OR t.category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
      SELECT 1 FROM transaction_tags tt WHERE tt.transaction_id = t.id AND tt.tag_id = sqlc.narg(tag_id)::uuid
  ))
  AND (sqlc.arg(keyword)::text = '' OR COALESCE(t.note, '') ILIKE '%' || sqlc.arg(keyword)::text || '%')
ORDER BY t.tx_date DESC, t.created_at DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: SummarizeTransactionsFiltered :one
SELECT
    COUNT(*)::bigint AS total_count,
    COALESCE(SUM(CASE WHEN t.type = 'EXPENSE' THEN t.base_amount ELSE 0 END), 0)::NUMERIC(18, 4) AS total_expense,
    COALESCE(SUM(CASE WHEN t.type = 'INCOME' THEN t.base_amount ELSE 0 END), 0)::NUMERIC(18, 4) AS total_income
FROM transactions t
WHERE t.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(start_date)::date IS NULL OR t.tx_date >= sqlc.narg(start_date)::date)
  AND (sqlc.narg(end_date)::date IS NULL OR t.tx_date <= sqlc.narg(end_date)::date)
  AND (sqlc.arg(tx_type)::text = '' OR t.type = sqlc.arg(tx_type)::text)
  AND (sqlc.narg(account_id)::uuid IS NULL OR t.account_id = sqlc.narg(account_id)::uuid OR t.to_account_id = sqlc.narg(account_id)::uuid)
  AND (sqlc.narg(category_id)::uuid IS NULL OR t.category_id = sqlc.narg(category_id)::uuid)
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
      SELECT 1 FROM transaction_tags tt WHERE tt.transaction_id = t.id AND tt.tag_id = sqlc.narg(tag_id)::uuid
  ))
  AND (sqlc.arg(keyword)::text = '' OR COALESCE(t.note, '') ILIKE '%' || sqlc.arg(keyword)::text || '%');
