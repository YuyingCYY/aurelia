-- ============================================================================
-- Recurring Rules (Fixed Expenses, Subscriptions & Loans)
-- ============================================================================

-- name: CreateRecurringRule :one
INSERT INTO recurring_rules (
    id, user_id, account_id, category_id, name, amount, currency,
    frequency, billing_day, start_date, end_date,
    is_loan, total_installments, paid_installments, principal_remaining, interest_rate, is_active
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
RETURNING id, user_id, account_id, category_id, name, amount, currency,
          frequency, billing_day, start_date, end_date,
          is_loan, total_installments, paid_installments, principal_remaining, interest_rate,
          is_active, last_generated_month, created_at;

-- name: ListRecurringRulesByUser :many
SELECT id, user_id, account_id, category_id, name, amount, currency,
       frequency, billing_day, start_date, end_date,
       is_loan, total_installments, paid_installments, principal_remaining, interest_rate,
       is_active, last_generated_month, created_at
FROM recurring_rules
WHERE user_id = $1
ORDER BY is_active DESC, billing_day ASC, created_at ASC;

-- name: UpdateRecurringRuleByUserAndID :one
UPDATE recurring_rules
SET account_id = $3,
    category_id = $4,
    name = $5,
    amount = $6,
    currency = $7,
    frequency = $8,
    billing_day = $9,
    start_date = $10,
    end_date = $11,
    is_loan = $12,
    total_installments = $13,
    paid_installments = $14,
    principal_remaining = $15,
    interest_rate = $16,
    is_active = $17
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, account_id, category_id, name, amount, currency,
          frequency, billing_day, start_date, end_date,
          is_loan, total_installments, paid_installments, principal_remaining, interest_rate,
          is_active, last_generated_month, created_at;

-- name: DeleteRecurringRuleByUserAndID :execrows
DELETE FROM recurring_rules
WHERE id = $1 AND user_id = $2;

-- ============================================================================
-- Income Profiles & Monthly Income Overrides
-- ============================================================================

-- name: CreateIncomeProfile :one
INSERT INTO income_profiles (id, user_id, name, pay_type, base_amount, annual_months, pay_day, currency, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, user_id, name, pay_type, base_amount, annual_months, pay_day, currency, is_active, created_at;

-- name: ListIncomeProfilesByUser :many
SELECT id, user_id, name, pay_type, base_amount, annual_months, pay_day, currency, is_active, created_at
FROM income_profiles
WHERE user_id = $1
ORDER BY is_active DESC, created_at ASC;

-- name: GetIncomeProfileByUserAndID :one
SELECT id, user_id, name, pay_type, base_amount, annual_months, pay_day, currency, is_active, created_at
FROM income_profiles
WHERE id = $1 AND user_id = $2;

-- name: UpdateIncomeProfileByUserAndID :one
UPDATE income_profiles
SET name = $3,
    pay_type = $4,
    base_amount = $5,
    annual_months = $6,
    pay_day = $7,
    currency = $8,
    is_active = $9
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, pay_type, base_amount, annual_months, pay_day, currency, is_active, created_at;

-- name: DeleteIncomeProfileByUserAndID :execrows
DELETE FROM income_profiles
WHERE id = $1 AND user_id = $2;

-- name: ListMonthlyIncomesByUserAndMonth :many
SELECT id, user_id, income_profile_id, year_month, expected_amount, actual_amount,
       adjustments, note, is_overridden, updated_at
FROM monthly_incomes
WHERE user_id = $1 AND year_month = $2
ORDER BY updated_at DESC;

-- name: UpsertMonthlyIncome :one
INSERT INTO monthly_incomes (
    id, user_id, income_profile_id, year_month, expected_amount, actual_amount,
    adjustments, note, is_overridden, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
ON CONFLICT (user_id, income_profile_id, year_month)
DO UPDATE SET
    expected_amount = EXCLUDED.expected_amount,
    actual_amount = EXCLUDED.actual_amount,
    adjustments = EXCLUDED.adjustments,
    note = EXCLUDED.note,
    is_overridden = EXCLUDED.is_overridden,
    updated_at = NOW()
RETURNING id, user_id, income_profile_id, year_month, expected_amount, actual_amount,
          adjustments, note, is_overridden, updated_at;
