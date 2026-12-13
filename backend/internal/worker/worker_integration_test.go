//go:build integration

package worker_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/cache"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
	"github.com/YuyingCYY/aurelia/backend/internal/worker"
)

type mockQuoteProvider struct {
	name       string
	onlySymbol string
	date       time.Time
	close      decimal.Decimal
	fail       bool
	called     int
}

func (m *mockQuoteProvider) Name() string { return m.name }
func (m *mockQuoteProvider) FetchQuotes(_ context.Context, symbols []string) ([]portfolio.QuoteData, error) {
	m.called++
	if m.fail {
		return nil, errors.New("upstream 503 unavailable")
	}
	out := make([]portfolio.QuoteData, 0, len(symbols))
	for _, s := range symbols {
		if m.onlySymbol != "" && s != m.onlySymbol {
			continue
		}
		out = append(out, portfolio.QuoteData{
			Symbol:        s,
			TradeDate:     m.date,
			Open:          m.close,
			High:          m.close,
			Low:           m.close,
			Close:         m.close,
			PrevClose:     m.close,
			ChangePercent: decimal.Zero,
			Source:        m.name,
		})
	}
	return out, nil
}

type mockFXProvider struct{}

func (m *mockFXProvider) Name() string { return "MOCK_FX" }
func (m *mockFXProvider) FetchRates(_ context.Context) ([]portfolio.FXRateData, error) {
	return []portfolio.FXRateData{
		{
			BaseCurrency:  "USD",
			QuoteCurrency: "TWD",
			RateDate:      time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
			Rate:          decimal.RequireFromString("32.150000"),
		},
	}, nil
}

func TestWorkerIntegration_FallbackHolidayLockAndFX(t *testing.T) {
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

	// Seed a user with an active US watchlist symbol
	cipher, _ := crypto.NewAESGCM([]byte("0123456789abcdef0123456789abcdef"))
	authSvc := auth.NewService(pool, auth.NewTokenManager("test-secret-32-chars-minimum-len!!"), cipher)
	reg, err := authSvc.Register(ctx, fmt.Sprintf("wrk-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "WorkerTest", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	portSvc := portfolio.NewService(pool)
	sym := strings.ToUpper(fmt.Sprintf("TST%s", uuid.NewString()[:4]))
	if err := portSvc.AddWatchlist(ctx, reg.User.ID, sym, "US", "Test Corp", "USD"); err != nil {
		t.Fatalf("add watchlist: %v", err)
	}

	tradeDate := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM stock_daily_prices WHERE symbol = $1`, sym)
	}()
	usFallback := &portfolio.FallbackMarketProvider{
		Primary:   &mockQuoteProvider{name: "FINNHUB", onlySymbol: sym, fail: true},
		Secondary: &mockQuoteProvider{name: "YAHOO", onlySymbol: sym, date: tradeDate, close: decimal.RequireFromString("188.25")},
	}

	runner := worker.NewMarketSyncRunner(pool, rdb, usFallback, usFallback, &mockFXProvider{})

	// 1. First sync: Primary fails -> Secondary succeeds -> writes price & SUCCESS job_run
	res, err := runner.SyncMarketPrices(ctx, "US")
	if err != nil || res.Status != "SUCCESS" || res.ProcessedCount < 1 {
		t.Fatalf("first sync failed: res=%+v err=%v", res, err)
	}

	// 2. Second scheduled sync on SAME trade_date -> MUST detect holiday and return SKIPPED_HOLIDAY!
	res2, err := runner.SyncMarketPrices(ctx, "US")
	if err != nil || res2.Status != "SKIPPED_HOLIDAY" || res2.ProcessedCount != 0 {
		t.Fatalf("expected SKIPPED_HOLIDAY on duplicate trade_date, got res=%+v err=%v", res2, err)
	}

	// 2b. Manual force-refresh on SAME trade_date -> MUST upsert and return SUCCESS!
	resManual, err := runner.SyncMarketPricesWithOptions(ctx, "US", true)
	if err != nil || resManual.Status != "SUCCESS" || resManual.ProcessedCount < 1 {
		t.Fatalf("expected manual forceRefresh SUCCESS on same trade_date, got res=%+v err=%v", resManual, err)
	}

	// 3. Distributed Lock: holding lock blocks concurrent execution with ErrLockBusy
	lock, acquired, err := worker.AcquireLock(ctx, rdb, "sync_us_stock_prices", 1*time.Minute)
	if err != nil || !acquired {
		t.Fatalf("expected to acquire lock, acquired=%v err=%v", acquired, err)
	}
	_, err = runner.SyncMarketPrices(ctx, "US")
	lock.Release(ctx)
	if !errors.Is(err, worker.ErrLockBusy) {
		t.Fatalf("expected ErrLockBusy while lock is held, got %v", err)
	}

	// 4. FX Sync
	fxRes, err := runner.SyncFXRates(ctx)
	if err != nil || fxRes.Status != "SUCCESS" || fxRes.ProcessedCount != 1 {
		t.Fatalf("fx sync failed: res=%+v err=%v", fxRes, err)
	}

	// 5. Verify job_runs persisted
	runs, err := runner.ListRecentJobRuns(ctx, 10)
	if err != nil || len(runs) < 3 {
		t.Fatalf("expected >=3 job runs, got len=%d err=%v", len(runs), err)
	}
}

func containsSymbol(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func TestListActiveSymbolsByMarket_ExcludesSoldOutUnlessWatchlisted(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://aurelia:aurelia_dev_password@localhost:5432/aurelia?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	cipher, _ := crypto.NewAESGCM([]byte("0123456789abcdef0123456789abcdef"))
	authSvc := auth.NewService(pool, auth.NewTokenManager("test-secret-32-chars-minimum-len!!"), cipher)
	reg, err := authSvc.Register(ctx, fmt.Sprintf("sold-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "SoldOutUser", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	portSvc := portfolio.NewService(pool)
	q := sqlc.New(pool)
	sym := strings.ToUpper(fmt.Sprintf("SLD%s", uuid.NewString()[:4]))

	// 1. Buy 10 shares -> MUST appear in active symbols list
	if _, err := portSvc.CreateTransaction(ctx, reg.User.ID, portfolio.CreateStockTxInput{
		Symbol:   sym,
		Market:   "US",
		SecurityName: "SoldOut Corp",
		Currency: "USD",
		Action:   "BUY",
		Shares:   "10",
		Price:    "100",
		TxDate:   "2026-12-01",
	}); err != nil {
		t.Fatalf("buy: %v", err)
	}
	active, err := q.ListActiveSymbolsByMarket(ctx, "US")
	if err != nil {
		t.Fatalf("ListActiveSymbolsByMarket after buy: %v", err)
	}
	if !containsSymbol(active, sym) {
		t.Fatalf("expected %s to be active while held", sym)
	}

	// 2. Sell all 10 shares (0 remaining) -> MUST drop out of active symbols list
	if _, err := portSvc.CreateTransaction(ctx, reg.User.ID, portfolio.CreateStockTxInput{
		Symbol:   sym,
		Market:   "US",
		SecurityName: "SoldOut Corp",
		Currency: "USD",
		Action:   "SELL",
		Shares:   "10",
		Price:    "120",
		TxDate:   "2026-12-02",
	}); err != nil {
		t.Fatalf("sell all: %v", err)
	}
	active, err = q.ListActiveSymbolsByMarket(ctx, "US")
	if err != nil {
		t.Fatalf("ListActiveSymbolsByMarket after sell all: %v", err)
	}
	if containsSymbol(active, sym) {
		t.Fatalf("expected sold-out symbol %s to be excluded from active sync list", sym)
	}

	// 3. Re-add to watchlist -> MUST re-enter active symbols list even with 0 held shares
	if err := portSvc.AddWatchlist(ctx, reg.User.ID, sym, "US", "SoldOut Corp", "USD"); err != nil {
		t.Fatalf("add watchlist: %v", err)
	}
	active, err = q.ListActiveSymbolsByMarket(ctx, "US")
	if err != nil {
		t.Fatalf("ListActiveSymbolsByMarket after watchlist: %v", err)
	}
	if !containsSymbol(active, sym) {
		t.Fatalf("expected watchlisted symbol %s to be included in active sync list", sym)
	}
}
