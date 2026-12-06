//go:build integration

package worker_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/cashflow"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/cache"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
	"github.com/YuyingCYY/aurelia/backend/internal/worker"
)

func TestCashflowJobsIntegration_RecurringEndOfMonthLoanPayoffAndIncomeIdempotency(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://aurelia:aurelia_dev_password@localhost:5432/aurelia?sslmode=disable"
	}
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379/0"
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	rdb, err := cache.NewRedis(ctx, redisURL)
	if err != nil {
		t.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	// Seed an isolated test user with default account & categories
	cipher, _ := crypto.NewAESGCM([]byte("0123456789abcdef0123456789abcdef"))
	authSvc := auth.NewService(pool, auth.NewTokenManager("test-secret-32-chars-minimum-len!!"), cipher)
	ledgerSvc := ledger.NewMetaService(pool)
	authSvc.SetOnUserRegistered(ledgerSvc.SeedDefaultsForUser)

	reg, err := authSvc.Register(ctx, fmt.Sprintf("cfjob-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "CFJobTest", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := reg.User.ID

	accounts, err := ledgerSvc.ListAccounts(ctx, userID, false)
	if err != nil || len(accounts) == 0 {
		t.Fatalf("list accounts: %v (len=%d)", err, len(accounts))
	}
	accountID := accounts[0].ID

	categories, err := ledgerSvc.ListCategories(ctx, userID, "EXPENSE")
	if err != nil || len(categories) == 0 {
		t.Fatalf("list categories: %v (len=%d)", err, len(categories))
	}
	categoryID := categories[0].ID

	cfSvc := cashflow.NewService(pool)
	runner := worker.NewMarketSyncRunner(pool, rdb, nil, nil, nil)

	// -------------------------------------------------------------------------
	// 1. Recurring rule with billing_day = 31 (End-of-month clamping + Idempotency)
	// -------------------------------------------------------------------------
	eomRule, err := cfSvc.CreateRecurring(ctx, userID, cashflow.UpsertRecurringInput{
		AccountID:  &accountID,
		CategoryID: &categoryID,
		Name:       "月末房租",
		Amount:     "25000",
		Currency:   "TWD",
		Frequency:  "MONTHLY",
		BillingDay: 31,
		StartDate:  "2026-01-01",
		IsLoan:     false,
		IsActive:   true,
	})
	if err != nil {
		t.Fatalf("create eom recurring rule: %v", err)
	}

	// Non-leap Feb 28 -> MUST trigger
	if _, err := runner.GenerateRecurringTransactions(ctx, time.Date(2026, 2, 28, 0, 5, 0, 0, time.UTC)); err != nil {
		t.Fatalf("generate recurring on 2026-02-28: %v", err)
	}
	countAfterFirst := countUserRecurringTx(t, ctx, pool, userID, eomRule.ID)
	if countAfterFirst != 1 {
		t.Fatalf("expected 1 recurring tx on 2026-02-28, got %d", countAfterFirst)
	}

	// Duplicate run on SAME date 2026-02-28 -> MUST be strictly idempotent
	if _, err := runner.GenerateRecurringTransactions(ctx, time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("duplicate generate recurring on 2026-02-28: %v", err)
	}
	if got := countUserRecurringTx(t, ctx, pool, userID, eomRule.ID); got != 1 {
		t.Fatalf("idempotency violated: expected 1 tx after duplicate run, got %d", got)
	}

	// Leap year 2028-02-28 -> MUST NOT trigger (clamped day is 29)
	if _, err := runner.GenerateRecurringTransactions(ctx, time.Date(2028, 2, 28, 0, 5, 0, 0, time.UTC)); err != nil {
		t.Fatalf("generate recurring on 2028-02-28: %v", err)
	}
	if got := countUserRecurringTx(t, ctx, pool, userID, eomRule.ID); got != 1 {
		t.Fatalf("leap year Feb 28 should not trigger billing_day=31, got %d", got)
	}

	// Leap year 2028-02-29 -> MUST trigger
	if _, err := runner.GenerateRecurringTransactions(ctx, time.Date(2028, 2, 29, 0, 5, 0, 0, time.UTC)); err != nil {
		t.Fatalf("generate recurring on 2028-02-29: %v", err)
	}
	if got := countUserRecurringTx(t, ctx, pool, userID, eomRule.ID); got != 2 {
		t.Fatalf("expected 2 recurring tx after 2028-02-29, got %d", got)
	}

	// -------------------------------------------------------------------------
	// 2. Loan final installment -> auto-deactivates and zeroes principal_remaining
	// -------------------------------------------------------------------------
	totalInst := int32(12)
	loanRule, err := cfSvc.CreateRecurring(ctx, userID, cashflow.UpsertRecurringInput{
		AccountID:          &accountID,
		CategoryID:         &categoryID,
		Name:               "汽車貸款",
		Amount:             "15000",
		Currency:           "TWD",
		Frequency:          "MONTHLY",
		BillingDay:         10,
		StartDate:          "2025-04-10",
		IsLoan:             true,
		TotalInstallments:  &totalInst,
		PaidInstallments:   11,
		PrincipalRemaining: "15000",
		InterestRate:       "0.025",
		IsActive:           true,
	})
	if err != nil {
		t.Fatalf("create loan rule: %v", err)
	}

	// Trigger final (12th) installment on 2026-03-10
	if _, err := runner.GenerateRecurringTransactions(ctx, time.Date(2026, 3, 10, 0, 5, 0, 0, time.UTC)); err != nil {
		t.Fatalf("generate loan final installment: %v", err)
	}
	if got := countUserRecurringTx(t, ctx, pool, userID, loanRule.ID); got != 1 {
		t.Fatalf("expected 1 loan tx on final installment, got %d", got)
	}

	var paid int32
	var principal decimal.Decimal
	var isActive bool
	if err := pool.QueryRow(ctx,
		`SELECT paid_installments, principal_remaining, is_active FROM recurring_rules WHERE id = $1`,
		loanRule.ID,
	).Scan(&paid, &principal, &isActive); err != nil {
		t.Fatalf("query loan rule state: %v", err)
	}
	if paid != 12 || !principal.IsZero() || isActive {
		t.Fatalf("expected paid=12, principal=0, is_active=false; got paid=%d principal=%s is_active=%v",
			paid, principal.String(), isActive)
	}

	// Next month 2026-04-10 -> paid-off loan MUST NOT trigger again
	if _, err := runner.GenerateRecurringTransactions(ctx, time.Date(2026, 4, 10, 0, 5, 0, 0, time.UTC)); err != nil {
		t.Fatalf("generate recurring on 2026-04-10: %v", err)
	}
	if got := countUserRecurringTx(t, ctx, pool, userID, loanRule.ID); got != 1 {
		t.Fatalf("paid-off loan triggered again: expected 1 tx, got %d", got)
	}

	// -------------------------------------------------------------------------
	// 3. Monthly Income generation: idempotency + preserves user overrides
	// -------------------------------------------------------------------------
	monthlyProf, err := cfSvc.CreateIncomeProfile(ctx, userID, cashflow.UpsertIncomeProfileInput{
		Name:         "正職月薪",
		PayType:      "MONTHLY",
		BaseAmount:   "80000",
		AnnualMonths: "12",
		PayDay:       5,
		Currency:     "TWD",
		IsActive:     true,
	})
	if err != nil {
		t.Fatalf("create monthly income profile: %v", err)
	}
	annualProf, err := cfSvc.CreateIncomeProfile(ctx, userID, cashflow.UpsertIncomeProfileInput{
		Name:         "顧問年約",
		PayType:      "ANNUAL",
		BaseAmount:   "1200000",
		AnnualMonths: "12",
		PayDay:       5,
		Currency:     "TWD",
		IsActive:     true,
	})
	if err != nil {
		t.Fatalf("create annual income profile: %v", err)
	}

	// Pre-override monthlyProf for 2026-05 before the scheduler runs
	if _, err := cfSvc.OverrideMonthlyIncome(ctx, userID, "2026-05", cashflow.OverrideMonthlyIncomeInput{
		IncomeProfileID: monthlyProf.ID,
		Adjustments: []cashflow.IncomeAdjustment{
			{Label: "績效獎金", Amount: "15000"},
		},
	}); err != nil {
		t.Fatalf("override monthly income: %v", err)
	}

	// Run scheduler for 2026-05
	if _, err := runner.GenerateMonthlyIncomes(ctx, time.Date(2026, 5, 1, 0, 10, 0, 0, time.UTC)); err != nil {
		t.Fatalf("generate monthly incomes (1st run): %v", err)
	}
	// Run scheduler a 2nd time for 2026-05 (idempotency check)
	if _, err := runner.GenerateMonthlyIncomes(ctx, time.Date(2026, 5, 1, 0, 20, 0, 0, time.UTC)); err != nil {
		t.Fatalf("generate monthly incomes (2nd run): %v", err)
	}

	rows, err := cfSvc.ListMonthlyIncomes(ctx, userID, "2026-05")
	if err != nil {
		t.Fatalf("list monthly incomes: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 monthly income rows for 2026-05, got %d", len(rows))
	}
	byProf := map[uuid.UUID]cashflow.MonthlyIncomeDTO{}
	for _, r := range rows {
		byProf[r.IncomeProfileID] = r
	}
	if got := byProf[monthlyProf.ID]; !got.IsOverridden || got.ActualAmount != "95000.0000" {
		t.Fatalf("overridden monthly income was clobbered: %+v", got)
	}
	if got := byProf[annualProf.ID]; got.IsOverridden || got.ExpectedAmount != "100000.0000" || got.ActualAmount != "100000.0000" {
		t.Fatalf("annual profile was not initialized accurately: %+v", got)
	}

	// -------------------------------------------------------------------------
	// 4. Redis distributed lock blocks concurrent recurring job execution
	// -------------------------------------------------------------------------
	lock, acquired, err := worker.AcquireLock(ctx, rdb, "generate_recurring_tx", 1*time.Minute)
	if err != nil || !acquired {
		t.Fatalf("acquire lock failed: acquired=%v err=%v", acquired, err)
	}
	_, err = runner.GenerateRecurringTransactions(ctx, time.Date(2026, 6, 1, 0, 5, 0, 0, time.UTC))
	lock.Release(ctx)
	if !errors.Is(err, worker.ErrLockBusy) {
		t.Fatalf("expected ErrLockBusy when lock held, got %v", err)
	}
}

func countUserRecurringTx(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID, ruleID uuid.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM transactions WHERE user_id = $1 AND recurring_rule_id = $2 AND source = 'RECURRING'`,
		userID, ruleID,
	).Scan(&count); err != nil {
		t.Fatalf("count recurring tx: %v", err)
	}
	return count
}
