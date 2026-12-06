//go:build integration

package portfolio_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func setupPortfolioRouter(t *testing.T) (*gin.Engine, func()) {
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

	r := gin.New()
	v1 := r.Group("/api/v1")
	auth.NewHandler(authSvc, false).RegisterRoutes(v1, nil)
	portfolio.NewHandler(portfolio.NewService(pool)).RegisterRoutes(v1, middleware.RequireAuth(authSvc))

	return r, func() { pool.Close() }
}

func doJSON(t *testing.T, r http.Handler, method, path string, body any, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func registerToken(t *testing.T, r http.Handler, prefix string) string {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        fmt.Sprintf("%s-%s@aurelia.test", prefix, uuid.NewString()[:8]),
		"password":     "Str0ngP@ssword!",
		"display_name": prefix,
	}, "")
	var env struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	return env.Data.AccessToken
}

func TestPortfolioIntegration_OversellBackdateWatchlistAndIDOR(t *testing.T) {
	r, cleanup := setupPortfolioRouter(t)
	defer cleanup()

	tokenA := registerToken(t, r, "stockalice")
	tokenB := registerToken(t, r, "stockbob")

	// 1. Buy 1000 shares of 2330.TW @ 900
	w := doJSON(t, r, http.MethodPost, "/api/v1/stocks/transactions", map[string]any{
		"symbol": "2330.TW", "market": "TW", "security_name": "台積電", "sector": "Semiconductors",
		"action": "BUY", "shares": "1000", "price": "900", "fee": "0", "tax": "0", "tx_date": "2026-06-01",
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("buy 2330.TW status=%d body=%s", w.Code, w.Body.String())
	}
	var buyResp struct{ Data portfolio.StockTxDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &buyResp)

	// 2. Oversell 1500 shares -> MUST fail with 400 INSUFFICIENT_SHARES
	w = doJSON(t, r, http.MethodPost, "/api/v1/stocks/transactions", map[string]any{
		"symbol": "2330.TW", "market": "TW",
		"action": "SELL", "shares": "1500", "price": "1000", "tx_date": "2026-06-10",
	}, tokenA)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on oversell, got %d body=%s", w.Code, w.Body.String())
	}

	// 3. Backdated buy of 1000 @ 800 on 2026-05-01 -> avg cost becomes 850.0000 across 2000 shares
	w = doJSON(t, r, http.MethodPost, "/api/v1/stocks/transactions", map[string]any{
		"symbol": "2330.TW", "market": "TW",
		"action": "BUY", "shares": "1000", "price": "800", "tx_date": "2026-05-01",
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("backdated buy status=%d", w.Code)
	}

	w = doJSON(t, r, http.MethodGet, "/api/v1/stocks/holdings/2330.TW", nil, tokenA)
	if w.Code != http.StatusOK {
		t.Fatalf("holding detail status=%d", w.Code)
	}
	var detail struct{ Data portfolio.HoldingDetailDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &detail)
	if detail.Data.Holding.AvgCost != "850.0000" || detail.Data.Holding.HeldShares != "2000.000000" {
		t.Fatalf("unexpected backdated holding: %+v", detail.Data.Holding)
	}

	// 4. IDOR: User B cannot delete User A's trade
	w = doJSON(t, r, http.MethodDelete, "/api/v1/stocks/transactions/"+buyResp.Data.ID.String(), nil, tokenB)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user stock tx delete, got %d", w.Code)
	}

	// 5. Watchlist add & list
	w = doJSON(t, r, http.MethodPost, "/api/v1/stocks/watchlist", map[string]any{
		"symbol": "NVDA", "market": "US", "name": "NVIDIA Corp", "currency": "USD",
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("add watchlist status=%d", w.Code)
	}
	w = doJSON(t, r, http.MethodGet, "/api/v1/stocks/watchlist", nil, tokenA)
	var wl struct{ Data []portfolio.WatchlistItemDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &wl)
	if len(wl.Data) != 1 || wl.Data[0].Symbol != "NVDA" {
		t.Fatalf("unexpected watchlist: %+v", wl.Data)
	}
}
