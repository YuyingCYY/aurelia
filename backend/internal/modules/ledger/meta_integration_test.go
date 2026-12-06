//go:build integration

package ledger_test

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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func setupLedgerMetaTest(t *testing.T) (*gin.Engine, *pgxpool.Pool, func()) {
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
	ledger.NewMetaHandler(metaSvc).RegisterRoutes(v1, middleware.RequireAuth(authSvc))

	return r, pool, func() { pool.Close() }
}

func doReq(t *testing.T, r http.Handler, method, path string, body any, bearer string) *httptest.ResponseRecorder {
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

func registerUser(t *testing.T, r http.Handler, prefix string) (userID, token string) {
	t.Helper()
	email := fmt.Sprintf("%s-%s@aurelia.test", prefix, uuid.NewString()[:8])
	w := doReq(t, r, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        email,
		"password":     "Str0ngP@ssword!",
		"display_name": prefix,
	}, "")
	if w.Code != http.StatusCreated {
		t.Fatalf("register %s failed: status=%d body=%s", prefix, w.Code, w.Body.String())
	}
	var env struct {
		Data struct {
			AccessToken string `json:"access_token"`
			User        struct {
				ID string `json:"id"`
			} `json:"user"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	return env.Data.User.ID, env.Data.AccessToken
}

func TestLedgerMetaIntegration_SeedIDORDeleteProtectionAndTags(t *testing.T) {
	r, pool, cleanup := setupLedgerMetaTest(t)
	defer cleanup()

	uidA, tokenA := registerUser(t, r, "alice")
	_, tokenB := registerUser(t, r, "bob")

	// 1. Default seeding verified on register
	w := doReq(t, r, http.MethodGet, "/api/v1/accounts", nil, tokenA)
	if w.Code != http.StatusOK {
		t.Fatalf("list accounts status=%d", w.Code)
	}
	var accEnv struct {
		Data []ledger.AccountDTO `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &accEnv)
	if len(accEnv.Data) != 1 || accEnv.Data[0].Type != "CASH" {
		t.Fatalf("expected 1 seeded CASH account, got %+v", accEnv.Data)
	}

	w = doReq(t, r, http.MethodGet, "/api/v1/categories", nil, tokenA)
	var catEnv struct {
		Data []ledger.CategoryDTO `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &catEnv)
	if len(catEnv.Data) < 10 {
		t.Fatalf("expected >=10 seeded categories, got %d", len(catEnv.Data))
	}
	catAID := catEnv.Data[0].ID.String()

	// 2. Create account with exact decimal precision
	w = doReq(t, r, http.MethodPost, "/api/v1/accounts", map[string]any{
		"name":            "玉山活存",
		"type":            "BANK",
		"currency":        "TWD",
		"initial_balance": "12345.6789",
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("create account status=%d body=%s", w.Code, w.Body.String())
	}
	var createdAcc struct {
		Data ledger.AccountDTO `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createdAcc)
	if createdAcc.Data.InitialBalance != "12345.6789" {
		t.Fatalf("decimal precision lost: got %q", createdAcc.Data.InitialBalance)
	}
	accAID := createdAcc.Data.ID.String()

	// 3. IDOR: User B cannot update or delete User A's account/category
	w = doReq(t, r, http.MethodDelete, "/api/v1/accounts/"+accAID, nil, tokenB)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user account delete (IDOR), got %d", w.Code)
	}
	w = doReq(t, r, http.MethodDelete, "/api/v1/categories/"+catAID, nil, tokenB)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user category delete (IDOR), got %d", w.Code)
	}

	// 4. Delete protection when account & category have linked transaction
	_, err := pool.Exec(context.Background(), `
		INSERT INTO transactions (id, user_id, account_id, category_id, type, amount, currency, exchange_rate, base_amount, tx_date)
		VALUES ($1, $2, $3, $4, 'EXPENSE', 250.5000, 'TWD', 1.000000, 250.5000, '2026-12-06')
	`, uuid.New(), uidA, accAID, catAID)
	if err != nil {
		t.Fatalf("insert test tx: %v", err)
	}

	w = doReq(t, r, http.MethodDelete, "/api/v1/accounts/"+accAID, nil, tokenA)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 CONFLICT deleting account with transactions, got %d", w.Code)
	}
	w = doReq(t, r, http.MethodDelete, "/api/v1/categories/"+catAID, nil, tokenA)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 CONFLICT deleting category with transactions, got %d", w.Code)
	}

	// Verify live balance reflects the 250.5000 expense: 12345.6789 - 250.5000 = 12095.1789
	w = doReq(t, r, http.MethodGet, "/api/v1/accounts", nil, tokenA)
	_ = json.Unmarshal(w.Body.Bytes(), &accEnv)
	var foundBalance string
	for _, a := range accEnv.Data {
		if a.ID.String() == accAID {
			foundBalance = a.CurrentBalance
		}
	}
	if foundBalance != "12095.1789" {
		t.Fatalf("expected live current_balance 12095.1789, got %q", foundBalance)
	}

	// Archive account succeeds and hides from default list
	w = doReq(t, r, http.MethodPut, "/api/v1/accounts/"+accAID, map[string]any{
		"name":            "玉山活存",
		"type":            "BANK",
		"currency":        "TWD",
		"initial_balance": "12345.6789",
		"is_archived":     true,
	}, tokenA)
	if w.Code != http.StatusOK {
		t.Fatalf("archive account status=%d body=%s", w.Code, w.Body.String())
	}
	w = doReq(t, r, http.MethodGet, "/api/v1/accounts", nil, tokenA)
	_ = json.Unmarshal(w.Body.Bytes(), &accEnv)
	if len(accEnv.Data) != 1 {
		t.Fatalf("expected archived account to be excluded by default, got %d", len(accEnv.Data))
	}

	// 5. Tags: duplicate for same user -> 409; same name for User B -> 201
	w = doReq(t, r, http.MethodPost, "/api/v1/tags", map[string]any{"name": "出差", "color": "#38bdf8"}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("create tag status=%d", w.Code)
	}
	w = doReq(t, r, http.MethodPost, "/api/v1/tags", map[string]any{"name": "出差"}, tokenA)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate tag for same user, got %d", w.Code)
	}
	w = doReq(t, r, http.MethodPost, "/api/v1/tags", map[string]any{"name": "出差"}, tokenB)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 for different user with same tag name, got %d", w.Code)
	}
}
