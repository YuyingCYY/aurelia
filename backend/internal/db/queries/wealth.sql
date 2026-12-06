-- ============================================================================
-- Net Worth Snapshots, FX Rates Lookup & Monthly Budgets
-- ============================================================================

-- name: ListAllUsersForSnapshot :many
SELECT id, base_currency
FROM users
ORDER BY created_at ASC;

-- name: ListLatestFXRates :many
SELECT DISTINCT ON (base_currency, quote_currency)
       base_currency, quote_currency, rate_date, rate
FROM fx_rates
ORDER BY base_currency, quote_currency, rate_date DESC;

-- name: UpsertNetWorthSnapshot :one
INSERT INTO net_worth_snapshots (
    user_id, snapshot_date, base_currency,
    cash_total, stock_market_value, stock_cost_basis, liabilities_total, net_worth
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id, snapshot_date) DO UPDATE
SET base_currency      = EXCLUDED.base_currency,
    cash_total         = EXCLUDED.cash_total,
    stock_market_value = EXCLUDED.stock_market_value,
    stock_cost_basis   = EXCLUDED.stock_cost_basis,
    liabilities_total  = EXCLUDED.liabilities_total,
    net_worth          = EXCLUDED.net_worth
RETURNING user_id, snapshot_date, base_currency,
          cash_total, stock_market_value, stock_cost_basis, liabilities_total, net_worth;

-- name: ListNetWorthSnapshotsByUser :many
SELECT user_id, snapshot_date, base_currency,
       cash_total, stock_market_value, stock_cost_basis, liabilities_total, net_worth
FROM net_worth_snapshots
WHERE user_id = $1
  AND snapshot_date >= $2
ORDER BY snapshot_date ASC;

-- name: ListActiveLoansByUser :many
SELECT id, currency, principal_remaining
FROM recurring_rules
WHERE user_id = $1
  AND is_loan = TRUE
  AND is_active = TRUE
  AND principal_remaining IS NOT NULL
  AND principal_remaining > 0;

-- name: ListBudgetsByUser :many
SELECT b.id, b.user_id, b.category_id,
       COALESCE(c.name, '每月總支出')::TEXT AS category_name,
       COALESCE(c.color, '#f59e0b')::TEXT AS category_color,
       b.amount, b.currency, b.alert_threshold
FROM budgets b
LEFT JOIN categories c ON c.id = b.category_id
WHERE b.user_id = $1
ORDER BY b.category_id NULLS FIRST, c.name ASC;

-- name: GetOverallBudgetByUser :one
SELECT id
FROM budgets
WHERE user_id = $1
  AND category_id IS NULL
LIMIT 1;

-- name: InsertOverallBudget :one
INSERT INTO budgets (id, user_id, category_id, amount, currency, alert_threshold)
VALUES ($1, $2, NULL, $3, $4, $5)
RETURNING id, user_id, category_id, amount, currency, alert_threshold;

-- name: UpsertCategoryBudget :one
INSERT INTO budgets (id, user_id, category_id, amount, currency, alert_threshold)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (user_id, category_id) DO UPDATE
SET amount = EXCLUDED.amount,
    currency = EXCLUDED.currency,
    alert_threshold = EXCLUDED.alert_threshold
RETURNING id, user_id, category_id, amount, currency, alert_threshold;

-- name: UpdateBudgetByUserAndID :one
UPDATE budgets
SET amount = $3,
    currency = $4,
    alert_threshold = $5
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, category_id, amount, currency, alert_threshold;

-- name: DeleteBudgetByUserAndID :execrows
DELETE FROM budgets
WHERE id = $1 AND user_id = $2;

-- name: SumMonthlyExpensesByCategory :many
SELECT category_id,
       COALESCE(SUM(base_amount), 0)::NUMERIC(18, 4) AS total_spent
FROM transactions
WHERE user_id = $1
  AND type = 'EXPENSE'
  AND tx_date >= $2
  AND tx_date <= $3
GROUP BY category_id;
