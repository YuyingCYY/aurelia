//go:build integration

package wealth_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/cashflow"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/wealth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/cache"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
	"github.com/YuyingCYY/aurelia/backend/internal/worker"
)

func TestWealthIntegration_MultiCurrencySnapshotIdempotencyAndBudgetAlerts(t *testing.T) {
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

	cipher, _ := crypto.NewAESGCM([]byte("0123456789abcdef0123456789abcdef"))
	authSvc := auth.NewService(pool, auth.NewTokenManager("test-secret-32-chars-minimum-len!!"), cipher)
	metaSvc := ledger.NewMetaService(pool)
	authSvc.SetOnUserRegistered(metaSvc.SeedDefaultsForUser)

	reg, err := authSvc.Register(ctx, fmt.Sprintf("wlth-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "WealthUser", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := reg.User.ID

	// Seed latest FX rate USD/TWD = 32.000000
	q := sqlc.New(pool)
	if err := q.UpsertFXRate(ctx, sqlc.UpsertFXRateParams{
		BaseCurrency:  "USD",
		QuoteCurrency: "TWD",
		RateDate:      pgtype.Date{Time: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC), Valid: true},
		Rate:          decimal.RequireFromString("32.000000"),
	}); err != nil {
		t.Fatalf("upsert fx rate: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM fx_rates WHERE rate_date = '2099-01-01'`)
	}()

	// Accounts: TWD Bank (100,000) + USD Brokerage (1,000 USD = 32,000 TWD)
	twdAcc, err := metaSvc.CreateAccount(ctx, userID, "玉山活存", "BANK", "TWD", "100000")
	if err != nil {
		t.Fatalf("create TWD account: %v", err)
	}
	if _, err := metaSvc.CreateAccount(ctx, userID, "美股複委託", "BROKERAGE", "USD", "1000"); err != nil {
		t.Fatalf("create USD account: %v", err)
	}

	// Stock holding: 10 shares @ 100 USD = 1,000 USD cost/value = 32,000 TWD
	portSvc := portfolio.NewService(pool)
	sym := fmt.Sprintf("WLT%s", uuid.NewString()[:4])
	if _, err := portSvc.CreateTransaction(ctx, userID, portfolio.CreateStockTxInput{
		Symbol:       sym,
		Market:       "US",
		SecurityName: "Wealth Test Inc",
		Action:       "BUY",
		Shares:       "10",
		Price:        "100",
		Fee:          "0",
		Tax:          "0",
		Currency:     "USD",
		TxDate:       "2026-12-01",
	}); err != nil {
		t.Fatalf("create stock tx: %v", err)
	}

	// Active loan: principal_remaining = 20,000 TWD
	cfSvc := cashflow.NewService(pool)
	totalInst := int32(24)
	if _, err := cfSvc.CreateRecurring(ctx, userID, cashflow.UpsertRecurringInput{
		Name:               "信貸",
		Amount:             "5000",
		Currency:           "TWD",
		Frequency:          "MONTHLY",
		BillingDay:         15,
		StartDate:          "2026-01-15",
		IsLoan:             true,
		TotalInstallments:  &totalInst,
		PaidInstallments:   20,
		PrincipalRemaining: "20000",
		IsActive:           true,
	}); err != nil {
		t.Fatalf("create loan: %v", err)
	}

	// 1. Run snapshot_daily_net_worth TWICE for same date -> strictly idempotent
	snapDate := time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC)
	runner := worker.NewMarketSyncRunner(pool, rdb, nil, nil, nil)
	if _, err := runner.SnapshotDailyNetWorth(ctx, snapDate); err != nil {
		t.Fatalf("snapshot 1st run: %v", err)
	}
	if _, err := runner.SnapshotDailyNetWorth(ctx, snapDate); err != nil {
		t.Fatalf("snapshot 2nd run: %v", err)
	}

	var snapCount int
	var cashTot, stockMV, liabTot, netWorth decimal.Decimal
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM net_worth_snapshots WHERE user_id = $1 AND snapshot_date = $2`,
		userID, snapDate.Format("2006-01-02"),
	).Scan(&snapCount); err != nil {
		t.Fatalf("count snapshots: %v", err)
	}
	if snapCount != 1 {
		t.Fatalf("expected 1 snapshot row after duplicate runs, got %d", snapCount)
	}

	if err := pool.QueryRow(ctx,
		`SELECT cash_total, stock_market_value, liabilities_total, net_worth
		 FROM net_worth_snapshots WHERE user_id = $1 AND snapshot_date = $2`,
		userID, snapDate.Format("2006-01-02"),
	).Scan(&cashTot, &stockMV, &liabTot, &netWorth); err != nil {
		t.Fatalf("query snapshot values: %v", err)
	}
	// Cash: 100,000 + 32,000 = 132,000; Stock: 32,000; Liab: 20,000; NetWorth: 144,000
	if !cashTot.Equal(decimal.RequireFromString("132000")) ||
		!stockMV.Equal(decimal.RequireFromString("32000")) ||
		!liabTot.Equal(decimal.RequireFromString("20000")) ||
		!netWorth.Equal(decimal.RequireFromString("144000")) {
		t.Fatalf("unexpected snapshot breakdown: cash=%s stock=%s liab=%s net=%s",
			cashTot, stockMV, liabTot, netWorth)
	}

	// 2. Budgets & 80%/100% alert evaluation
	wealthSvc := wealth.NewService(pool, metaSvc, portSvc)
	cats, err := metaSvc.ListCategories(ctx, userID, "EXPENSE")
	if err != nil || len(cats) == 0 {
		t.Fatalf("list categories: %v", err)
	}
	foodCatID := cats[0].ID

	// Upsert overall budget twice -> must remain a single overall budget
	overall1, err := wealthSvc.UpsertBudget(ctx, userID, wealth.UpsertBudgetInput{
		CategoryID:     nil,
		Amount:         "12000",
		Currency:       "TWD",
		AlertThreshold: 80,
	})
	if err != nil {
		t.Fatalf("upsert overall budget 1: %v", err)
	}
	overall2, err := wealthSvc.UpsertBudget(ctx, userID, wealth.UpsertBudgetInput{
		CategoryID:     nil,
		Amount:         "10000",
		Currency:       "TWD",
		AlertThreshold: 80,
	})
	if err != nil {
		t.Fatalf("upsert overall budget 2: %v", err)
	}
	if overall1.ID != overall2.ID {
		t.Fatalf("overall budget upsert created duplicate row: %s vs %s", overall1.ID, overall2.ID)
	}

	if _, err := wealthSvc.UpsertBudget(ctx, userID, wealth.UpsertBudgetInput{
		CategoryID:     &foodCatID,
		Amount:         "5000",
		Currency:       "TWD",
		AlertThreshold: 80,
	}); err != nil {
		t.Fatalf("upsert category budget: %v", err)
	}

	// Add 4,500 expense in food category -> category is 90% (WARNING), overall is 45% (OK)
	txSvc := ledger.NewTxService(pool)
	ym := time.Now().UTC().Format("2006-01")
	txDate := ym + "-02"
	if _, err := txSvc.Create(ctx, userID, ledger.UpsertTransactionInput{
		AccountID:  &twdAcc.ID,
		CategoryID: &foodCatID,
		Type:       "EXPENSE",
		Amount:     "4500",
		Currency:   "TWD",
		TxDate:     txDate,
		Note:       "聚餐",
	}); err != nil {
		t.Fatalf("create expense 1: %v", err)
	}

	dash, err := wealthSvc.GetDashboardNetWorth(ctx, userID, 30, ym)
	if err != nil {
		t.Fatalf("get dashboard: %v", err)
	}
	if len(dash.Alerts) != 1 || dash.Alerts[0].Status != "WARNING" || dash.Alerts[0].UsagePercent != "90.00" {
		t.Fatalf("expected 1 WARNING alert at 90.00%%, got %+v", dash.Alerts)
	}

	// Add another 6,000 expense -> total 10,500 -> both category (210%) and overall (105%) are EXCEEDED
	if _, err := txSvc.Create(ctx, userID, ledger.UpsertTransactionInput{
		AccountID:  &twdAcc.ID,
		CategoryID: &foodCatID,
		Type:       "EXPENSE",
		Amount:     "6000",
		Currency:   "TWD",
		TxDate:     txDate,
		Note:       "大餐",
	}); err != nil {
		t.Fatalf("create expense 2: %v", err)
	}

	dash2, err := wealthSvc.GetDashboardNetWorth(ctx, userID, 30, ym)
	if err != nil {
		t.Fatalf("get dashboard 2: %v", err)
	}
	if len(dash2.Alerts) != 2 {
		t.Fatalf("expected 2 EXCEEDED alerts, got %+v", dash2.Alerts)
	}
	for _, a := range dash2.Alerts {
		if a.Status != "EXCEEDED" {
			t.Fatalf("expected EXCEEDED status, got %+v", a)
		}
	}

	// Delete overall budget
	if err := wealthSvc.DeleteBudget(ctx, userID, overall2.ID); err != nil {
		t.Fatalf("delete budget: %v", err)
	}
}
