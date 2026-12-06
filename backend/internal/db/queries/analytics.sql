-- ============================================================================
-- Expense Analytics (Strictly EXPENSE only; excludes INCOME & TRANSFER)
-- ============================================================================

-- name: SumExpenseInRange :one
SELECT COALESCE(SUM(base_amount), 0)::NUMERIC(18, 4) AS total
FROM transactions
WHERE user_id = $1
  AND type = 'EXPENSE'
  AND tx_date >= $2
  AND tx_date <= $3;

-- name: ExpenseBreakdownByCategory :many
SELECT
    t.category_id,
    COALESCE(c.name, '未分類')::text AS category_name,
    COALESCE(c.color, '#64748b')::text AS color,
    SUM(t.base_amount)::NUMERIC(18, 4) AS total_amount,
    COUNT(*)::bigint AS tx_count
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id AND c.user_id = t.user_id
WHERE t.user_id = $1
  AND t.type = 'EXPENSE'
  AND t.tx_date >= $2
  AND t.tx_date <= $3
GROUP BY t.category_id, c.name, c.color
ORDER BY total_amount DESC, category_name ASC;

-- name: ExpenseTopTags :many
SELECT
    tg.id AS tag_id,
    tg.name AS tag_name,
    COALESCE(tg.color, '#eab308')::text AS color,
    SUM(t.base_amount)::NUMERIC(18, 4) AS total_amount,
    COUNT(DISTINCT t.id)::bigint AS tx_count
FROM transactions t
JOIN transaction_tags tt ON tt.transaction_id = t.id
JOIN tags tg ON tg.id = tt.tag_id AND tg.user_id = t.user_id
WHERE t.user_id = $1
  AND t.type = 'EXPENSE'
  AND t.tx_date >= $2
  AND t.tx_date <= $3
GROUP BY tg.id, tg.name, tg.color
ORDER BY total_amount DESC, tg.name ASC
LIMIT 10;

-- name: ExpenseDailyTrend :many
SELECT
    to_char(tx_date, 'YYYY-MM-DD')::text AS bucket,
    SUM(base_amount)::NUMERIC(18, 4) AS total_amount
FROM transactions
WHERE user_id = $1
  AND type = 'EXPENSE'
  AND tx_date >= $2
  AND tx_date <= $3
GROUP BY to_char(tx_date, 'YYYY-MM-DD')
ORDER BY bucket ASC;

-- name: ExpenseMonthlyTrend :many
SELECT
    to_char(tx_date, 'YYYY-MM')::text AS bucket,
    SUM(base_amount)::NUMERIC(18, 4) AS total_amount
FROM transactions
WHERE user_id = $1
  AND type = 'EXPENSE'
  AND tx_date >= $2
  AND tx_date <= $3
GROUP BY to_char(tx_date, 'YYYY-MM')
ORDER BY bucket ASC;
