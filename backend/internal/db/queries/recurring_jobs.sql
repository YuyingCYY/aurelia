-- ============================================================================
-- Automated Recurring Expense & Monthly Income Generation Jobs
-- ============================================================================

-- name: ListDueRecurringRules :many
SELECT id, user_id, account_id, category_id, name, amount, currency,
       frequency, billing_day, start_date, end_date,
       is_loan, total_installments, paid_installments, principal_remaining, interest_rate,
       is_active, last_generated_month, created_at
FROM recurring_rules
WHERE is_active = TRUE
  AND start_date <= $1
  AND (end_date IS NULL OR end_date >= $1)
  AND COALESCE(last_generated_month, '') <> $2
ORDER BY created_at ASC;

-- name: InsertRecurringTransaction :exec
INSERT INTO transactions (
    id, user_id, account_id, category_id, recurring_rule_id,
    type, amount, currency, exchange_rate, base_amount,
    tx_date, note, source
)
VALUES ($1, $2, $3, $4, $5, 'EXPENSE', $6, $7, 1.000000, $6, $8, $9, 'RECURRING');

-- name: MarkRecurringRuleGenerated :exec
UPDATE recurring_rules
SET last_generated_month = $2,
    paid_installments = $3,
    principal_remaining = $4,
    is_active = $5
WHERE id = $1;

-- name: ListActiveIncomeProfilesAllUsers :many
SELECT id, user_id, name, pay_type, base_amount, annual_months, pay_day, currency, is_active, created_at
FROM income_profiles
WHERE is_active = TRUE
ORDER BY created_at ASC;

-- name: InsertMonthlyIncomeIfNotExists :execrows
INSERT INTO monthly_incomes (
    id, user_id, income_profile_id, year_month, expected_amount, actual_amount,
    adjustments, is_overridden, updated_at
)
VALUES ($1, $2, $3, $4, $5, $5, '[]'::jsonb, FALSE, NOW())
ON CONFLICT (user_id, income_profile_id, year_month) DO NOTHING;
