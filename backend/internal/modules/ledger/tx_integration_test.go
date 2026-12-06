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

func setupTxTestRouter(t *testing.T) (*gin.Engine, func()) {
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

	return r, func() { pool.Close() }
}

func TestTransactionsIntegration_CRUDTransfersFiltersAndIDOR(t *testing.T) {
	r, cleanup := setupTxTestRouter(t)
	defer cleanup()

	_, tokenA := registerUser(t, r, "txalice")
	_, tokenB := registerUser(t, r, "txbob")

	// Create Bank (10000) and Brokerage (2000) accounts for User A
	w := doReq(t, r, http.MethodPost, "/api/v1/accounts", map[string]any{
		"name": "玉山活存", "type": "BANK", "currency": "TWD", "initial_balance": "10000.0000",
	}, tokenA)
	var bankAcc struct{ Data ledger.AccountDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &bankAcc)

	w = doReq(t, r, http.MethodPost, "/api/v1/accounts", map[string]any{
		"name": "證券交割戶", "type": "BROKERAGE", "currency": "TWD", "initial_balance": "2000.0000",
	}, tokenA)
	var brokerAcc struct{ Data ledger.AccountDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &brokerAcc)

	// Fetch seeded expense category & create a tag
	w = doReq(t, r, http.MethodGet, "/api/v1/categories?type=EXPENSE", nil, tokenA)
	var cats struct{ Data []ledger.CategoryDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &cats)
	expCatID := cats.Data[0].ID

	w = doReq(t, r, http.MethodPost, "/api/v1/tags", map[string]any{"name": "外食"}, tokenA)
	var tagResp struct{ Data ledger.TagDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &tagResp)

	// 1. Create two small decimal expenses: 0.10 + 0.20 = 0.3000 exact!
	w = doReq(t, r, http.MethodPost, "/api/v1/transactions", map[string]any{
		"account_id": bankAcc.Data.ID, "category_id": expCatID,
		"type": "EXPENSE", "amount": "0.1", "currency": "TWD",
		"tx_date": "2026-12-05", "note": "咖啡測試", "tag_ids": []any{tagResp.Data.ID},
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("create tx1 status=%d body=%s", w.Code, w.Body.String())
	}
	var tx1 struct{ Data ledger.TransactionDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &tx1)
	if len(tx1.Data.Tags) != 1 || tx1.Data.Tags[0].Name != "外食" {
		t.Fatalf("expected 1 tag attached, got %+v", tx1.Data.Tags)
	}

	w = doReq(t, r, http.MethodPost, "/api/v1/transactions", map[string]any{
		"account_id": bankAcc.Data.ID, "category_id": expCatID,
		"type": "EXPENSE", "amount": "0.2", "currency": "TWD",
		"tx_date": "2026-12-06", "note": "點心",
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("create tx2 status=%d", w.Code)
	}

	// 2. Edge case: Same-account transfer MUST be rejected with 400
	w = doReq(t, r, http.MethodPost, "/api/v1/transactions", map[string]any{
		"account_id": bankAcc.Data.ID, "to_account_id": bankAcc.Data.ID,
		"type": "TRANSFER", "amount": "5000", "currency": "TWD", "tx_date": "2026-12-06",
	}, tokenA)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for same-account transfer, got %d", w.Code)
	}

	// 3. Valid account transfer: 5000 from Bank -> Brokerage
	w = doReq(t, r, http.MethodPost, "/api/v1/transactions", map[string]any{
		"account_id": bankAcc.Data.ID, "to_account_id": brokerAcc.Data.ID,
		"type": "TRANSFER", "amount": "5000.0000", "currency": "TWD",
		"tx_date": "2026-12-06", "note": "轉入交割戶",
	}, tokenA)
	if w.Code != http.StatusCreated {
		t.Fatalf("create transfer status=%d body=%s", w.Code, w.Body.String())
	}

	// Verify transfer is EXCLUDED from total_expense & total_income!
	w = doReq(t, r, http.MethodGet, "/api/v1/transactions?year_month=2026-12", nil, tokenA)
	if w.Code != http.StatusOK {
		t.Fatalf("list tx status=%d body=%s", w.Code, w.Body.String())
	}
	var listResp struct {
		Data ledger.ListTransactionsResult `json:"data"`
		Meta struct {
			Total int64 `json:"total"`
		} `json:"meta"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &listResp)
	if listResp.Meta.Total != 3 {
		t.Fatalf("expected 3 total transactions, got %d", listResp.Meta.Total)
	}
	if listResp.Data.Summary.TotalExpense != "0.3000" {
		t.Fatalf("expected total_expense 0.3000 (excluding transfer), got %q", listResp.Data.Summary.TotalExpense)
	}
	if listResp.Data.Summary.TotalIncome != "0.0000" {
		t.Fatalf("expected total_income 0.0000, got %q", listResp.Data.Summary.TotalIncome)
	}

	// Verify account live balances: Bank = 10000 - 0.3 - 5000 = 4999.7000; Brokerage = 2000 + 5000 = 7000.0000
	w = doReq(t, r, http.MethodGet, "/api/v1/accounts", nil, tokenA)
	var accs struct{ Data []ledger.AccountDTO `json:"data"` }
	_ = json.Unmarshal(w.Body.Bytes(), &accs)
	balances := map[string]string{}
	for _, a := range accs.Data {
		balances[a.ID.String()] = a.CurrentBalance
	}
	if balances[bankAcc.Data.ID.String()] != "4999.7000" || balances[brokerAcc.Data.ID.String()] != "7000.0000" {
		t.Fatalf("unexpected account balances after transfer: bank=%s brokerage=%s",
			balances[bankAcc.Data.ID.String()], balances[brokerAcc.Data.ID.String()])
	}

	// 4. Filter by tag_id & keyword, and verify invalid date range returns 400
	w = doReq(t, r, http.MethodGet, "/api/v1/transactions?tag_id="+tagResp.Data.ID.String()+"&q=咖啡", nil, tokenA)
	_ = json.Unmarshal(w.Body.Bytes(), &listResp)
	if listResp.Meta.Total != 1 {
		t.Fatalf("expected 1 filtered tx by tag+keyword, got %d", listResp.Meta.Total)
	}
	w = doReq(t, r, http.MethodGet, "/api/v1/transactions?start_date=2026-12-10&end_date=2026-12-01", nil, tokenA)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid date range, got %d", w.Code)
	}

	// 5. IDOR: User B cannot delete User A's tx or create tx using User A's account
	w = doReq(t, r, http.MethodDelete, "/api/v1/transactions/"+tx1.Data.ID.String(), nil, tokenB)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user tx delete (IDOR), got %d", w.Code)
	}
	w = doReq(t, r, http.MethodPost, "/api/v1/transactions", map[string]any{
		"account_id": bankAcc.Data.ID, "type": "EXPENSE", "amount": "100", "tx_date": "2026-12-06",
	}, tokenB)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when User B tries to use User A's account, got %d", w.Code)
	}
}
