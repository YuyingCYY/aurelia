//go:build integration

package cashflow_test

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
	"github.com/YuyingCYY/aurelia/backend/internal/modules/cashflow"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func setupCashflowRouter(t *testing.T) (*gin.Engine, func()) {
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
	cashflow.NewHandler(cashflow.NewService(pool)).RegisterRoutes(v1, middleware.RequireAuth(authSvc))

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

func TestCashflowIntegration_LoanTrackingMonthlyOverrideAndIDOR(t *testing.T) {
	r, cleanup := setupCashflowRouter(t)
	defer cleanup()

	tokenA := registerToken(t, r, "cfalice")
	tokenB := registerToken(t, r, "cfbob")

	// 1. Create Loan Recurring Rule
	w := doJSON(t, r, http.MethodPost, "/api/v1/recurring", map[string]any{
		"name": "車貸", "amount": "15000", "currency": "TWD",
		"frequency": "MONTHLY", "billing_day": 31, "start_date": "2025-12-01",
		"is_loan": true, "total_installments": 60, "paid_installments": 12,
		"principal_remaining": "480000.0000", "interest_rate": "2.1500",
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("create loan status=%d body=%s", w.Code, w.Body.String())
	}
	var recEnv struct{ Data cashflow.RecurringRuleDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &recEnv)
	if recEnv.Data.RemainingInstallments != 48 || recEnv.Data.LoanProgressPercent != "20.00" {
		t.Fatalf("unexpected loan progress: %+v", recEnv.Data)
	}

	// IDOR: User B cannot delete User A's recurring rule
	w = doJSON(t, r, http.MethodDelete, "/api/v1/recurring/"+recEnv.Data.ID.String(), nil, tokenB)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user recurring delete, got %d", w.Code)
	}

	// 2. Create ANNUAL Income Profile (1,400,000 / 14 = 100,000/month)
	w = doJSON(t, r, http.MethodPost, "/api/v1/incomes/profiles", map[string]any{
		"name": "本業年薪", "pay_type": "ANNUAL", "base_amount": "1400000",
		"annual_months": "14", "pay_day": 5, "currency": "TWD",
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("create income profile status=%d body=%s", w.Code, w.Body.String())
	}
	var profEnv struct{ Data cashflow.IncomeProfileDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &profEnv)
	if profEnv.Data.ExpectedMonthly != "100000.0000" {
		t.Fatalf("expected monthly 100000.0000, got %s", profEnv.Data.ExpectedMonthly)
	}

	// Synthesized monthly view before override
	w = doJSON(t, r, http.MethodGet, "/api/v1/incomes/monthly?year_month=2026-12", nil, tokenA)
	var mEnv struct{ Data []cashflow.MonthlyIncomeDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &mEnv)
	if len(mEnv.Data) != 1 || mEnv.Data[0].IsOverridden || mEnv.Data[0].ActualAmount != "100000.0000" {
		t.Fatalf("unexpected synthesized monthly income: %+v", mEnv.Data)
	}

	// Override 2026-12 with overtime (+4200) and unpaid leave (-2100) => 102100.0000
	w = doJSON(t, r, http.MethodPut, "/api/v1/incomes/monthly/2026-12", map[string]any{
		"income_profile_id": profEnv.Data.ID,
		"adjustments": []map[string]any{
			{"label": "加班費", "amount": "4200"},
			{"label": "事假", "amount": "-2100"},
		},
		"note": "年底專案加班",
	}, tokenA)
	if w.Code != http.StatusOK {
		t.Fatalf("override monthly status=%d body=%s", w.Code, w.Body.String())
	}
	var ovEnv struct{ Data cashflow.MonthlyIncomeDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &ovEnv)
	if !ovEnv.Data.IsOverridden || ovEnv.Data.ActualAmount != "102100.0000" {
		t.Fatalf("unexpected overridden income: %+v", ovEnv.Data)
	}

	// IDOR: User B cannot override User A's income profile
	w = doJSON(t, r, http.MethodPut, "/api/v1/incomes/monthly/2026-12", map[string]any{
		"income_profile_id": profEnv.Data.ID,
		"actual_amount":     "999999",
	}, tokenB)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user income override, got %d", w.Code)
	}
}
