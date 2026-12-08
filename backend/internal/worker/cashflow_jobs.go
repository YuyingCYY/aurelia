package worker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/cashflow"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/notify"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/wealth"
)

func nowInTaipei() time.Time {
	loc, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return time.Now().In(loc)
}

func dateOnlyUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// isRuleDueOnDate checks whether a recurring rule's billing day and frequency align with targetDate.
// Uses cashflow.ResolveBillingDate so billing_day 29/30/31 clamps to Feb 28/29 or Apr/Jun/Sep/Nov 30.
func isRuleDueOnDate(rule sqlc.RecurringRule, targetDate time.Time) bool {
	due := cashflow.ResolveBillingDate(targetDate.Year(), targetDate.Month(), int(rule.BillingDay))
	if due.Day() != targetDate.Day() {
		return false
	}

	start := rule.StartDate.Time
	switch strings.ToUpper(strings.TrimSpace(rule.Frequency)) {
	case "MONTHLY":
		return true
	case "QUARTERLY":
		monthsDiff := (targetDate.Year()-start.Year())*12 + int(targetDate.Month()-start.Month())
		return monthsDiff >= 0 && monthsDiff%3 == 0
	case "YEARLY":
		return targetDate.Month() == start.Month()
	default:
		return false
	}
}

// GenerateRecurringTransactions generates due RECURRING expense transactions for targetDate.
// Strictly idempotent via Redis distributed lock and last_generated_month guard.
// Automatically advances loan installments and deactivates paid-off loans on final installment.
func (r *MarketSyncRunner) GenerateRecurringTransactions(ctx context.Context, targetDate time.Time) (*SyncResult, error) {
	const jobName = "generate_recurring_tx"

	lock, acquired, err := AcquireLock(ctx, r.rdb, jobName, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, ErrLockBusy
	}
	defer lock.Release(ctx)

	if targetDate.IsZero() {
		targetDate = nowInTaipei()
	}
	day := dateOnlyUTC(targetDate)
	yearMonth := day.Format("2006-01")

	run, err := r.q.CreateJobRun(ctx, sqlc.CreateJobRunParams{
		ID:      uuid.New(),
		JobName: jobName,
	})
	if err != nil {
		return nil, fmt.Errorf("create recurring job run: %w", err)
	}

	rules, err := r.q.ListDueRecurringRules(ctx, sqlc.ListDueRecurringRulesParams{
		StartDate:          pgtype.Date{Time: day, Valid: true},
		LastGeneratedMonth: pgtype.Text{String: yearMonth, Valid: true},
	})
	if err != nil {
		r.finishRun(ctx, run.ID, "FAILED", 0, err.Error())
		return nil, fmt.Errorf("list due recurring rules: %w", err)
	}

	processed := 0
	for _, rule := range rules {
		if !isRuleDueOnDate(rule, day) {
			continue
		}

		if err := r.applyRecurringRule(ctx, rule, day, yearMonth); err != nil {
			r.finishRun(ctx, run.ID, "FAILED", processed, err.Error())
			return nil, fmt.Errorf("apply recurring rule %s: %w", rule.ID, err)
		}
		processed++
	}

	r.finishRun(ctx, run.ID, "SUCCESS", processed, "")
	return &SyncResult{Status: "SUCCESS", ProcessedCount: processed}, nil
}

func (r *MarketSyncRunner) applyRecurringRule(ctx context.Context, rule sqlc.RecurringRule, day time.Time, yearMonth string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := r.q.WithTx(tx)
	if err := qtx.InsertRecurringTransaction(ctx, sqlc.InsertRecurringTransactionParams{
		ID:              uuid.New(),
		UserID:          rule.UserID,
		AccountID:       rule.AccountID,
		CategoryID:      rule.CategoryID,
		RecurringRuleID: uuid.NullUUID{UUID: rule.ID, Valid: true},
		Amount:          rule.Amount,
		Currency:        rule.Currency,
		TxDate:          pgtype.Date{Time: day, Valid: true},
		Note:            pgtype.Text{String: rule.Name, Valid: true},
	}); err != nil {
		return fmt.Errorf("insert recurring transaction: %w", err)
	}

	paid := rule.PaidInstallments
	principal := rule.PrincipalRemaining
	isActive := rule.IsActive

	if rule.IsLoan {
		paid++
		if principal.Valid {
			nextPrincipal := principal.Decimal.Sub(rule.Amount)
			if nextPrincipal.IsNegative() {
				nextPrincipal = decimal.Zero
			}
			principal = decimal.NullDecimal{Decimal: nextPrincipal, Valid: true}
		}
		if rule.TotalInstallments.Valid && paid >= rule.TotalInstallments.Int32 {
			isActive = false
			if principal.Valid {
				principal = decimal.NullDecimal{Decimal: decimal.Zero, Valid: true}
			}
		}
	}

	if err := qtx.MarkRecurringRuleGenerated(ctx, sqlc.MarkRecurringRuleGeneratedParams{
		ID:                 rule.ID,
		LastGeneratedMonth: pgtype.Text{String: yearMonth, Valid: true},
		PaidInstallments:   paid,
		PrincipalRemaining: principal,
		IsActive:           isActive,
	}); err != nil {
		return fmt.Errorf("mark recurring rule generated: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}

	// Non-blocking async loan payoff alert (never fails the recurring transaction)
	if r.alerter != nil && rule.IsLoan && !isActive && rule.TotalInstallments.Valid && paid >= rule.TotalInstallments.Int32 {
		_ = r.alerter.EnqueueAlert(ctx, rule.UserID, notify.Message{
			EventType: notify.EventLoanPayoff,
			Title:     fmt.Sprintf("貸款已全數清償：%s", rule.Name),
			Body:      fmt.Sprintf("恭喜！「%s」已完成最後一期（第 %d/%d 期）扣款，系統已自動停用後續排程扣款。", rule.Name, paid, rule.TotalInstallments.Int32),
			Severity:  "INFO",
		})
	}
	return nil
}

// GenerateMonthlyIncomes initializes monthly_incomes rows for all active income profiles
// for targetDate's YYYY-MM. Uses ON CONFLICT DO NOTHING so existing or manually overridden
// rows are never overwritten.
func (r *MarketSyncRunner) GenerateMonthlyIncomes(ctx context.Context, targetDate time.Time) (*SyncResult, error) {
	const jobName = "generate_monthly_incomes"

	lock, acquired, err := AcquireLock(ctx, r.rdb, jobName, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, ErrLockBusy
	}
	defer lock.Release(ctx)

	if targetDate.IsZero() {
		targetDate = nowInTaipei()
	}
	yearMonth := dateOnlyUTC(targetDate).Format("2006-01")

	run, err := r.q.CreateJobRun(ctx, sqlc.CreateJobRunParams{
		ID:      uuid.New(),
		JobName: jobName,
	})
	if err != nil {
		return nil, fmt.Errorf("create monthly income job run: %w", err)
	}

	profiles, err := r.q.ListActiveIncomeProfilesAllUsers(ctx)
	if err != nil {
		r.finishRun(ctx, run.ID, "FAILED", 0, err.Error())
		return nil, fmt.Errorf("list active income profiles: %w", err)
	}

	processed := 0
	for _, p := range profiles {
		annualMonths := p.AnnualMonths
		if !annualMonths.IsPositive() {
			annualMonths = decimal.NewFromInt(12)
		}
		expected, err := cashflow.CalculateMonthlyExpectedIncome(p.PayType, p.BaseAmount, annualMonths)
		if err != nil {
			r.finishRun(ctx, run.ID, "FAILED", processed, err.Error())
			return nil, fmt.Errorf("calculate expected income for profile %s: %w", p.ID, err)
		}

		affected, err := r.q.InsertMonthlyIncomeIfNotExists(ctx, sqlc.InsertMonthlyIncomeIfNotExistsParams{
			ID:              uuid.New(),
			UserID:          p.UserID,
			IncomeProfileID: uuid.NullUUID{UUID: p.ID, Valid: true},
			YearMonth:       yearMonth,
			ExpectedAmount:  expected,
		})
		if err != nil {
			r.finishRun(ctx, run.ID, "FAILED", processed, err.Error())
			return nil, fmt.Errorf("insert monthly income for profile %s: %w", p.ID, err)
		}
		processed += int(affected)
	}

	r.finishRun(ctx, run.ID, "SUCCESS", processed, "")
	return &SyncResult{Status: "SUCCESS", ProcessedCount: processed}, nil
}

// SnapshotDailyNetWorth computes and upserts daily net worth snapshots for all users.
// Strictly idempotent via Redis distributed lock and ON CONFLICT (user_id, snapshot_date) DO UPDATE.
func (r *MarketSyncRunner) SnapshotDailyNetWorth(ctx context.Context, targetDate time.Time) (*SyncResult, error) {
	const jobName = "snapshot_daily_net_worth"

	lock, acquired, err := AcquireLock(ctx, r.rdb, jobName, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, ErrLockBusy
	}
	defer lock.Release(ctx)

	if targetDate.IsZero() {
		targetDate = nowInTaipei()
	}

	run, err := r.q.CreateJobRun(ctx, sqlc.CreateJobRunParams{
		ID:      uuid.New(),
		JobName: jobName,
	})
	if err != nil {
		return nil, fmt.Errorf("create net worth snapshot job run: %w", err)
	}

	wealthSvc := wealth.NewService(r.pool, ledger.NewMetaService(r.pool), portfolio.NewService(r.pool))
	processed, err := wealthSvc.TakeSnapshotsAllUsers(ctx, targetDate)
	if err != nil {
		r.finishRun(ctx, run.ID, "FAILED", processed, err.Error())
		return nil, fmt.Errorf("snapshot daily net worth: %w", err)
	}

	r.finishRun(ctx, run.ID, "SUCCESS", processed, "")
	return &SyncResult{Status: "SUCCESS", ProcessedCount: processed}, nil
}
