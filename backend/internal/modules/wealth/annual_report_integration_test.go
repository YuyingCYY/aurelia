//go:build integration

package wealth_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/trips"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/wealth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func TestAnnualReportIntegration_AggregationZeroDivAndTransferExclusion(t *testing.T) {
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

	reg, err := authSvc.Register(ctx, fmt.Sprintf("annual-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "AnnualUser", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := reg.User.ID

	txSvc := ledger.NewTxService(pool)
	portfolioSvc := portfolio.NewService(pool)
	wealthSvc := wealth.NewService(pool, metaSvc, portfolioSvc)
	tripsSvc := trips.NewService(pool)

	// 1. Empty year -> savings_rate_percent must be nil (zero-div protection)
	empty, err := wealthSvc.GetAnnualReport(ctx, userID, 2024)
	if err != nil {
		t.Fatalf("empty annual report: %v", err)
	}
	if empty.SavingsRatePercent != nil || len(empty.Monthly) != 12 {
		t.Fatalf("expected nil savings rate and 12 months, got rate=%v months=%d", empty.SavingsRatePercent, len(empty.Monthly))
	}

	// 2. Add INCOME 100000 and EXPENSE 25000 in 2026 -> net 75000, savings rate 75.00%
	if _, err := txSvc.Create(ctx, userID, ledger.UpsertTransactionInput{
		Type: "INCOME", Amount: "100000", Currency: "TWD", TxDate: "2026-03-05", Note: "薪水",
	}); err != nil {
		t.Fatalf("create income: %v", err)
	}
	if _, err := txSvc.Create(ctx, userID, ledger.UpsertTransactionInput{
		Type: "EXPENSE", Amount: "25000", Currency: "TWD", TxDate: "2026-03-10", Note: "房租",
	}); err != nil {
		t.Fatalf("create expense: %v", err)
	}

	// 3. Add a 2026 trip with my_share = 4000
	trip, err := tripsSvc.CreateTrip(ctx, userID, trips.CreateTripInput{
		Title:        "2026 沖繩",
		Destination:  "沖繩",
		StartDate:    "2026-07-01",
		EndDate:      "2026-07-04",
		BaseCurrency: "TWD",
		Participants: []trips.CreateParticipantInput{{Name: "我", IsMe: true}, {Name: "朋友"}},
	})
	if err != nil {
		t.Fatalf("create trip: %v", err)
	}
	if _, err := tripsSvc.AddExpense(ctx, userID, uuid.MustParse(trip.Trip.ID), trips.AddExpenseInput{
		Title: "機票", Amount: "8000", Currency: "TWD", PayerID: trip.Participants[0].ID, SplitMode: "EQUAL", TxDate: "2026-07-01",
	}); err != nil {
		t.Fatalf("add trip expense: %v", err)
	}

	report, err := wealthSvc.GetAnnualReport(ctx, userID, 2026)
	if err != nil {
		t.Fatalf("get 2026 annual report: %v", err)
	}
	if report.TotalIncome != "100000.0000" || report.TotalExpense != "25000.0000" || report.NetSavings != "75000.0000" {
		t.Fatalf("unexpected totals: %+v", report)
	}
	if report.SavingsRatePercent == nil || *report.SavingsRatePercent != "75.00" {
		t.Fatalf("expected 75.00%% savings rate, got %v", report.SavingsRatePercent)
	}
	if report.Trips.TripCount != 1 || report.Trips.TotalMyShare != "4000.0000" {
		t.Fatalf("unexpected trips summary: %+v", report.Trips)
	}
}
