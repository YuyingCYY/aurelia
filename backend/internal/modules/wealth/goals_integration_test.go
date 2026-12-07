//go:build integration

package wealth_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/wealth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func TestFinancialGoalsIntegration_LinkedAccountProjectionAndTenantIsolation(t *testing.T) {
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

	userA, err := authSvc.Register(ctx, fmt.Sprintf("goalA-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "GoalUserA", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register A: %v", err)
	}
	userB, err := authSvc.Register(ctx, fmt.Sprintf("goalB-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "GoalUserB", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register B: %v", err)
	}

	savingsAcc, err := metaSvc.CreateAccount(ctx, userA.User.ID, "緊急預備金專戶", "BANK", "TWD", "150000")
	if err != nil {
		t.Fatalf("create savings account: %v", err)
	}

	// Seed 3-month transactions: +180,000 income, -90,000 expense -> avg monthly savings = +30,000
	txSvc := ledger.NewTxService(pool)
	today := time.Now().UTC().Format("2006-01-02")
	if _, err := txSvc.Create(ctx, userA.User.ID, ledger.UpsertTransactionInput{
		AccountID: &savingsAcc.ID,
		Type:      "INCOME",
		Amount:    "180000",
		Currency:  "TWD",
		TxDate:    today,
		Note:      "近三月薪資",
	}); err != nil {
		t.Fatalf("create income: %v", err)
	}
	if _, err := txSvc.Create(ctx, userA.User.ID, ledger.UpsertTransactionInput{
		AccountID: &savingsAcc.ID,
		Type:      "EXPENSE",
		Amount:    "90000",
		Currency:  "TWD",
		TxDate:    today,
		Note:      "近三月支出",
	}); err != nil {
		t.Fatalf("create expense: %v", err)
	}
	// savingsAcc live balance is now 150,000 + 180,000 - 90,000 = 240,000

	wealthSvc := wealth.NewService(pool, metaSvc, portfolio.NewService(pool))
	goal, err := wealthSvc.CreateGoal(ctx, userA.User.ID, wealth.UpsertGoalInput{
		Name:            "緊急預備金",
		Category:        "EMERGENCY_FUND",
		TargetAmount:    "300000",
		CurrentAmount:   "0",
		LinkedAccountID: &savingsAcc.ID,
		Currency:        "TWD",
	})
	if err != nil {
		t.Fatalf("create goal: %v", err)
	}
	// Remaining 300,000 - 240,000 = 60,000; avg savings = 30,000/mo -> 2 months!
	if goal.EffectiveCurrentAmount != "240000.0000" || goal.ProgressPercent != "80.00" {
		t.Fatalf("linked account balance not reflected: %+v", goal)
	}
	if goal.EstimatedMonthsToGoal == nil || *goal.EstimatedMonthsToGoal != 2 {
		t.Fatalf("expected 2 estimated months, got %+v", goal)
	}

	// Tenant isolation: User B cannot delete User A's goal
	if err := wealthSvc.DeleteGoal(ctx, userB.User.ID, goal.ID); !errors.Is(err, wealth.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant delete, got %v", err)
	}

	if err := wealthSvc.DeleteGoal(ctx, userA.User.ID, goal.ID); err != nil {
		t.Fatalf("delete own goal: %v", err)
	}
}
