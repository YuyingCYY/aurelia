-- name: PingDB :one
SELECT 1::int AS ok;

-- name: ListAccountsByUser :many
SELECT id, user_id, name, type, currency, initial_balance, is_archived, created_at
FROM accounts
WHERE user_id = $1
ORDER BY created_at ASC;
