//go:build integration

package ledger_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func setupAnalyticsRouter(t *testing.T) (*gin.Engine, func()) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://aurelia:aurelia_dev_password@localhost:5432/aurelia?sslmode=disable"
	}

	pool, err := db.NewPool(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	cipher, _ := crypto.NewAESGCM([]byte("0123456789abcdef0123456789abcdef"))
	tokens := auth.NewTokenManager("integration-test-jwt-secret-32-bytes!!")
	authSvc := auth.NewService(pool, tokens, cipher)
	metaSvc := ledger.NewMetaService(pool)
	authSvc.SetOnUserRegistered(metaSvc.SeedDefaultsForUser)

	r := gin.New()
	v1 := r.Group("/api/v1")
	auth.NewHandler(authSvc, false).RegisterRoutes(v1, nil)
	authMW := middleware.RequireAuth(authSvc)
	ledger.NewMetaHandler(metaSvc).RegisterRoutes(v1, authMW)
	ledger.NewTxHandler(ledger.NewTxService(pool)).RegisterRoutes(v1, authMW)
	ledger.NewAnalyticsHandler(ledger.NewAnalyticsService(pool)).RegisterRoutes(v1, authMW)

	return r, func() { pool.Close() }
}

func TestAnalyticsIntegration_EmptyMonthMoMAndCrossYear(t *testing.T) {
	r, cleanup := setupAnalyticsRouter(t)
	defer cleanup()

	_, token := registerUser(t, r, "analytics")

	// 1. Empty month returns 0.0000, nil MoM, empty slices
	w := doReq(t, r, http.MethodGet, "/api/v1/analytics/expenses?year_month=2025-05", nil, token)
	if w.Code != http.StatusOK {
		t.Fatalf("empty month status=%d body=%s", w.Code, w.Body.String())
	}
	var env struct {
		Data ledger.ExpenseAnalyticsDTO `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	if env.Data.TotalExpense != "0.0000" || env.Data.MoMChangePercent != nil || len(env.Data.ByCategory) != 0 {
		t.Fatalf("unexpected empty analytics: %+v", env.Data)
	}

	// Fetch categories & create tag
	w = doReq(t, r, http.MethodGet, "/api/v1/categories?type=EXPENSE", nil, token)
	var cats struct{ Data []ledger.CategoryDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &cats)
	cat1, cat2 := cats.Data[0].ID, cats.Data[1].ID

	w = doReq(t, r, http.MethodPost, "/api/v1/tags", map[string]any{"name": "聚餐"}, token)
	var tagResp struct{ Data ledger.TagDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &tagResp)

	// Seed cross-year expenses: 2025-12 = 1000, 2026-01 = 1500 (cat1: 1200 [80%], cat2: 300 [20%])
	_ = doReq(t, r, http.MethodPost, "/api/v1/transactions", map[string]any{
		"category_id": cat1, "type": "EXPENSE", "amount": "1000", "tx_date": "2025-12-15",
	}, token)
	_ = doReq(t, r, http.MethodPost, "/api/v1/transactions", map[string]any{
		"category_id": cat1, "type": "EXPENSE", "amount": "1200", "tx_date": "2026-01-10", "tag_ids": []any{tagResp.Data.ID},
	}, token)
	_ = doReq(t, r, http.MethodPost, "/api/v1/transactions", map[string]any{
		"category_id": cat2, "type": "EXPENSE", "amount": "300", "tx_date": "2026-01-20",
	}, token)

	// 2. Single month 2026-01 -> MoM vs 2025-12 = +50.00%, ratios 80.00% & 20.00%, DAILY granularity
	w = doReq(t, r, http.MethodGet, "/api/v1/analytics/expenses?year_month=2026-01", nil, token)
	if w.Code != http.StatusOK {
		t.Fatalf("2026-01 analytics status=%d", w.Code)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	if env.Data.TotalExpense != "1500.0000" || env.Data.PrevTotalExpense != "1000.0000" {
		t.Fatalf("unexpected totals: cur=%s prev=%s", env.Data.TotalExpense, env.Data.PrevTotalExpense)
	}
	if env.Data.MoMChangePercent == nil || *env.Data.MoMChangePercent != "50.00" {
		t.Fatalf("expected MoM 50.00, got %v", env.Data.MoMChangePercent)
	}
	if env.Data.Period.Granularity != "DAILY" || len(env.Data.ByCategory) != 2 || env.Data.ByCategory[0].RatioPercent != "80.00" {
		t.Fatalf("unexpected breakdown: %+v", env.Data)
	}
	if len(env.Data.ByTag) != 1 || env.Data.ByTag[0].TagName != "聚餐" {
		t.Fatalf("unexpected top tags: %+v", env.Data.ByTag)
	}

	// 3. Cross-year > 62 days -> MONTHLY granularity with buckets 2025-12 and 2026-01
	w = doReq(t, r, http.MethodGet, "/api/v1/analytics/expenses?start_date=2025-11-01&end_date=2026-02-28", nil, token)
	if w.Code != http.StatusOK {
		t.Fatalf("cross-year status=%d", w.Code)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	if env.Data.Period.Granularity != "MONTHLY" || len(env.Data.Trend) != 2 {
		t.Fatalf("expected MONTHLY trend with 2 buckets, got granularity=%s trend=%+v", env.Data.Period.Granularity, env.Data.Trend)
	}
}
