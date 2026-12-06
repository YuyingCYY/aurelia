-- ============================================================================
-- Accounts (Tenant-isolated by user_id)
-- ============================================================================

-- name: CreateAccount :one
INSERT INTO accounts (id, user_id, name, type, currency, initial_balance)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, user_id, name, type, currency, initial_balance, is_archived, created_at;

-- name: ListAccountsWithBalanceByUser :many
SELECT
    a.id,
    a.user_id,
    a.name,
    a.type,
    a.currency,
    a.initial_balance,
    (
        a.initial_balance
        + COALESCE((SELECT SUM(t.amount) FROM transactions t WHERE t.user_id = a.user_id AND t.account_id = a.id AND t.type = 'INCOME'), 0)
        - COALESCE((SELECT SUM(t.amount) FROM transactions t WHERE t.user_id = a.user_id AND t.account_id = a.id AND t.type = 'EXPENSE'), 0)
        - COALESCE((SELECT SUM(t.amount) FROM transactions t WHERE t.user_id = a.user_id AND t.account_id = a.id AND t.type = 'TRANSFER'), 0)
        + COALESCE((SELECT SUM(t.amount) FROM transactions t WHERE t.user_id = a.user_id AND t.to_account_id = a.id AND t.type = 'TRANSFER'), 0)
    )::NUMERIC(18, 4) AS current_balance,
    a.is_archived,
    a.created_at
FROM accounts a
WHERE a.user_id = $1
  AND ($2::bool OR a.is_archived = FALSE)
ORDER BY a.is_archived ASC, a.created_at ASC;

-- name: GetAccountByUserAndID :one
SELECT id, user_id, name, type, currency, initial_balance, is_archived, created_at
FROM accounts
WHERE id = $1 AND user_id = $2;

-- name: UpdateAccountByUserAndID :one
UPDATE accounts
SET name = $3,
    type = $4,
    currency = $5,
    initial_balance = $6,
    is_archived = $7
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, type, currency, initial_balance, is_archived, created_at;

-- name: CountTransactionsByAccount :one
SELECT COUNT(*)::bigint
FROM transactions
WHERE user_id = $1 AND (account_id = $2 OR to_account_id = $2);

-- name: DeleteAccountByUserAndID :execrows
DELETE FROM accounts
WHERE id = $1 AND user_id = $2;

-- ============================================================================
-- Categories (Tenant-isolated by user_id)
-- ============================================================================

-- name: CreateCategory :one
INSERT INTO categories (id, user_id, name, type, icon, color, is_system, sort_order)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, user_id, name, type, icon, color, is_system, sort_order;

-- name: ListCategoriesByUser :many
SELECT id, user_id, name, type, icon, color, is_system, sort_order
FROM categories
WHERE user_id = $1
  AND ($2::text = '' OR type = $2)
ORDER BY type ASC, sort_order ASC, name ASC;

-- name: UpdateCategoryByUserAndID :one
UPDATE categories
SET name = $3,
    icon = $4,
    color = $5,
    sort_order = $6
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, type, icon, color, is_system, sort_order;

-- name: CountTransactionsByCategory :one
SELECT COUNT(*)::bigint
FROM transactions
WHERE user_id = $1 AND category_id = $2;

-- name: DeleteCategoryByUserAndID :execrows
DELETE FROM categories
WHERE id = $1 AND user_id = $2;

-- ============================================================================
-- Tags (Tenant-isolated by user_id)
-- ============================================================================

-- name: CreateTag :one
INSERT INTO tags (id, user_id, name, color)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, name, color;

-- name: ListTagsByUser :many
SELECT id, user_id, name, color
FROM tags
WHERE user_id = $1
ORDER BY name ASC;

-- name: DeleteTagByUserAndID :execrows
DELETE FROM tags
WHERE id = $1 AND user_id = $2;
