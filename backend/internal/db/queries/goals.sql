-- ============================================================================
-- Financial Goals & 3-Month Savings Cashflow Queries
-- ============================================================================

-- name: ListFinancialGoalsByUser :many
SELECT id, user_id, name, category, target_amount, current_amount,
       linked_account_id, currency, target_date, created_at, updated_at
FROM financial_goals
WHERE user_id = $1
ORDER BY created_at ASC;

-- name: CreateFinancialGoal :one
INSERT INTO financial_goals (
    id, user_id, name, category, target_amount, current_amount,
    linked_account_id, currency, target_date
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, user_id, name, category, target_amount, current_amount,
          linked_account_id, currency, target_date, created_at, updated_at;

-- name: UpdateFinancialGoalByUserAndID :one
UPDATE financial_goals
SET name              = $3,
    category          = $4,
    target_amount     = $5,
    current_amount    = $6,
    linked_account_id = $7,
    currency          = $8,
    target_date       = $9,
    updated_at        = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, category, target_amount, current_amount,
          linked_account_id, currency, target_date, created_at, updated_at;

-- name: DeleteFinancialGoalByUserAndID :execrows
DELETE FROM financial_goals
WHERE id = $1 AND user_id = $2;

-- name: SumCashflowByTypeInRange :many
SELECT type, COALESCE(SUM(base_amount), 0)::NUMERIC(18, 4) AS total_amount
FROM transactions
WHERE user_id = $1
  AND type IN ('INCOME', 'EXPENSE')
  AND tx_date >= $2
  AND tx_date <= $3
GROUP BY type;
