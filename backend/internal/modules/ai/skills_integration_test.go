//go:build integration

package ai_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/ai"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/cashflow"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/wealth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func TestCoreSkillsIntegration_EmptyDataAntiHallucinationAndPIIScrubbing(t *testing.T) {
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
	metaSvc := ledger.NewMetaService(pool)
	authSvc.SetOnUserRegistered(metaSvc.SeedDefaultsForUser)

	userEmail := fmt.Sprintf("skills-%s@aurelia.test", uuid.NewString()[:8])
	reg, err := authSvc.Register(ctx, userEmail, "Str0ngP@ssword!", "林保密", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := reg.User.ID

	analyticsSvc := ledger.NewAnalyticsService(pool)
	cfSvc := cashflow.NewService(pool)
	portSvc := portfolio.NewService(pool)
	wealthSvc := wealth.NewService(pool, metaSvc, portSvc)

	registry := ai.NewToolRegistry()
	ai.RegisterCoreSkills(registry, analyticsSvc, cfSvc, portSvc, wealthSvc)

	ym := time.Now().UTC().Format("2006-01")

	// -------------------------------------------------------------------------
	// 1. Empty account -> all 3 skills return structured empty payloads (has_data=false)
	// -------------------------------------------------------------------------
	for _, toolName := range []string{
		ai.ToolGetExpenseAnalytics,
		ai.ToolGetCashflowOverview,
		ai.ToolGetStockPortfolio,
	} {
		tr := registry.Execute(ctx, userID, ai.ToolCall{
			Name: toolName,
			Args: map[string]any{"year_month": ym},
		})
		if tr.Error != "" {
			t.Fatalf("%s returned error on empty account: %s", toolName, tr.Error)
		}
		m, ok := tr.Output.(map[string]any)
		if !ok {
			t.Fatalf("%s output is not map: %T", toolName, tr.Output)
		}
		if hasData, _ := m["has_data"].(bool); hasData {
			t.Fatalf("%s expected has_data=false on empty account, got %+v", toolName, m)
		}
	}

	// -------------------------------------------------------------------------
	// 2. Populated account with intentional PII embedded in names -> zero PII leak
	// -------------------------------------------------------------------------
	accounts, _ := metaSvc.ListAccounts(ctx, userID, false)
	cats, _ := metaSvc.ListCategories(ctx, userID, "EXPENSE")
	txSvc := ledger.NewTxService(pool)

	if _, err := txSvc.Create(ctx, userID, ledger.UpsertTransactionInput{
		AccountID:  &accounts[0].ID,
		CategoryID: &cats[0].ID,
		Type:       "EXPENSE",
		Amount:     "3600",
		Currency:   "TWD",
		TxDate:     ym + "-03",
		Note:       "聯絡 " + userEmail + " 卡號 4111-2222-3333-4444",
	}); err != nil {
		t.Fatalf("create expense: %v", err)
	}

	totalInst := int32(12)
	if _, err := cfSvc.CreateRecurring(ctx, userID, cashflow.UpsertRecurringInput{
		Name:               "信貸 帳號 00812345678901 電話 0912345678",
		Amount:             "12000",
		Currency:           "TWD",
		Frequency:          "MONTHLY",
		BillingDay:         10,
		StartDate:          ym + "-01",
		IsLoan:             true,
		TotalInstallments:  &totalInst,
		PaidInstallments:   2,
		PrincipalRemaining: "120000",
		IsActive:           true,
	}); err != nil {
		t.Fatalf("create loan: %v", err)
	}

	sym := fmt.Sprintf("SKL%s", uuid.NewString()[:4])
	if _, err := portSvc.CreateTransaction(ctx, userID, portfolio.CreateStockTxInput{
		Symbol:       sym,
		Market:       "US",
		SecurityName: "Skill Test Corp",
		Action:       "BUY",
		Shares:       "5",
		Price:        "200",
		Fee:          "0",
		Tax:          "0",
		Currency:     "USD",
		TxDate:       ym + "-02",
	}); err != nil {
		t.Fatalf("create stock tx: %v", err)
	}

	piiSecrets := []string{userEmail, "林保密", "4111-2222-3333-4444", "00812345678901", "0912345678"}

	for _, toolName := range []string{
		ai.ToolGetExpenseAnalytics,
		ai.ToolGetCashflowOverview,
		ai.ToolGetStockPortfolio,
	} {
		tr := registry.Execute(ctx, userID, ai.ToolCall{
			Name: toolName,
			Args: map[string]any{"year_month": ym, "market": "ALL"},
		})
		if tr.Error != "" {
			t.Fatalf("%s returned error: %s", toolName, tr.Error)
		}
		m := tr.Output.(map[string]any)
		if hasData, _ := m["has_data"].(bool); !hasData {
			t.Fatalf("%s expected has_data=true, got %+v", toolName, m)
		}

		rawBytes, _ := json.Marshal(tr.Output)
		raw := string(rawBytes)
		for _, secret := range piiSecrets {
			if strings.Contains(raw, secret) {
				t.Fatalf("%s leaked PII (%q) in tool output: %s", toolName, secret, raw)
			}
		}
	}
}
