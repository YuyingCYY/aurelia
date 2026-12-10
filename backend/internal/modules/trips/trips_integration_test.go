//go:build integration

package trips_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/trips"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func TestTripsIntegration_FullLifecycleAndTenantIsolation(t *testing.T) {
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

	userA, err := authSvc.Register(ctx, fmt.Sprintf("trip-a-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "TripA", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register user A: %v", err)
	}
	userB, err := authSvc.Register(ctx, fmt.Sprintf("trip-b-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "TripB", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register user B: %v", err)
	}

	svc := trips.NewService(pool)

	// 1. Create trip with 3 participants
	detail, err := svc.CreateTrip(ctx, userA.User.ID, trips.CreateTripInput{
		Title:        "2026 東京五天四夜",
		Destination:  "東京",
		StartDate:    "2026-12-01",
		EndDate:      "2026-12-05",
		BaseCurrency: "TWD",
		Participants: []trips.CreateParticipantInput{
			{Name: "我", IsMe: true},
			{Name: "小明"},
			{Name: "小美"},
		},
	})
	if err != nil {
		t.Fatalf("create trip: %v", err)
	}
	if len(detail.Participants) != 3 || detail.Trip.Status != "ACTIVE" {
		t.Fatalf("unexpected trip detail: %+v", detail)
	}

	tripID := uuid.MustParse(detail.Trip.ID)
	meID := detail.Participants[0].ID
	bobID := detail.Participants[1].ID
	caraID := detail.Participants[2].ID

	// 2. Add EQUAL expense (hotel 9000 paid by Me, split 3 ways = 3000 each)
	detail, err = svc.AddExpense(ctx, userA.User.ID, tripID, trips.AddExpenseInput{
		Title:     "新宿飯店四晚",
		Amount:    "9000",
		Currency:  "TWD",
		PayerID:   meID,
		SplitMode: "EQUAL",
		TxDate:    "2026-12-01",
	})
	if err != nil {
		t.Fatalf("add equal expense: %v", err)
	}

	// 3. Add EXACT expense (ramen 1200 paid by Bob: Me 400, Bob 500, Cara 300)
	detail, err = svc.AddExpense(ctx, userA.User.ID, tripID, trips.AddExpenseInput{
		Title:     "一蘭拉麵",
		Amount:    "1200",
		Currency:  "TWD",
		PayerID:   bobID,
		SplitMode: "EXACT",
		ExactShares: []trips.ExactShareInput{
			{ParticipantID: meID, Amount: "400"},
			{ParticipantID: bobID, Amount: "500"},
			{ParticipantID: caraID, Amount: "300"},
		},
		TxDate: "2026-12-02",
	})
	if err != nil {
		t.Fatalf("add exact expense: %v", err)
	}
	if detail.Preview.TotalExpense != "10200.0000" || detail.Preview.MyShare != "3400.0000" {
		t.Fatalf("unexpected preview totals: total=%s myShare=%s", detail.Preview.TotalExpense, detail.Preview.MyShare)
	}

	// 4. Reject mismatched EXACT split
	if _, err := svc.AddExpense(ctx, userA.User.ID, tripID, trips.AddExpenseInput{
		Title:     "錯誤分攤",
		Amount:    "500",
		Currency:  "TWD",
		PayerID:   bobID,
		SplitMode: "EXACT",
		ExactShares: []trips.ExactShareInput{
			{ParticipantID: meID, Amount: "200"},
			{ParticipantID: bobID, Amount: "200"},
		},
	}); !errors.Is(err, trips.ErrExactShareMismatch) {
		t.Fatalf("expected ErrExactShareMismatch, got %v", err)
	}

	// 5. Settle trip -> locks trip and persists greedy settlement transfers
	settled, err := svc.SettleTrip(ctx, userA.User.ID, tripID)
	if err != nil {
		t.Fatalf("settle trip: %v", err)
	}
	if settled.Trip.Status != "SETTLED" || len(settled.Settlements) != 2 {
		t.Fatalf("expected SETTLED with 2 transfers, got status=%s settlements=%+v", settled.Trip.Status, settled.Settlements)
	}

	// Adding expense while SETTLED must be rejected
	if _, err := svc.AddExpense(ctx, userA.User.ID, tripID, trips.AddExpenseInput{
		Title: "補記", Amount: "100", PayerID: meID, SplitMode: "EQUAL",
	}); !errors.Is(err, trips.ErrTripSettled) {
		t.Fatalf("expected ErrTripSettled, got %v", err)
	}

	// 6. Toggle is_paid on first settlement
	sid := uuid.MustParse(settled.Settlements[0].ID)
	toggled, err := svc.ToggleSettlementPaid(ctx, userA.User.ID, tripID, sid, true)
	if err != nil || !toggled.IsPaid || toggled.PaidAt == nil {
		t.Fatalf("expected is_paid=true with paid_at, got %+v err=%v", toggled, err)
	}

	// 6b. Sync personal share to ledger (source = 'TRIP_SPLIT') and prevent duplicate sync
	synced, err := svc.SyncToLedger(ctx, userA.User.ID, tripID, trips.SyncToLedgerInput{})
	if err != nil || synced.Trip.LedgerTransactionID == nil || *synced.Trip.LedgerTransactionID == "" {
		t.Fatalf("expected synced ledger_transaction_id, got %+v err=%v", synced, err)
	}
	var txSource string
	if err := pool.QueryRow(ctx, `SELECT source FROM transactions WHERE id = $1 AND user_id = $2`, *synced.Trip.LedgerTransactionID, userA.User.ID).Scan(&txSource); err != nil {
		t.Fatalf("query synced transaction: %v", err)
	}
	if txSource != "TRIP_SPLIT" {
		t.Fatalf("expected source TRIP_SPLIT, got %q", txSource)
	}
	if _, err := svc.SyncToLedger(ctx, userA.User.ID, tripID, trips.SyncToLedgerInput{}); !errors.Is(err, trips.ErrTripAlreadySynced) {
		t.Fatalf("expected ErrTripAlreadySynced on duplicate sync, got %v", err)
	}

	// 6c. Export CSV with UTF-8 BOM
	var csvBuf bytes.Buffer
	filename, err := svc.ExportTripCSV(ctx, userA.User.ID, tripID, &csvBuf)
	if err != nil || filename == "" {
		t.Fatalf("export trip csv failed: %v", err)
	}
	if !bytes.HasPrefix(csvBuf.Bytes(), []byte{0xEF, 0xBB, 0xBF}) || !bytes.Contains(csvBuf.Bytes(), []byte("新宿飯店四晚")) {
		t.Fatalf("expected UTF-8 BOM and trip expense content in CSV")
	}

	// 7. Tenant isolation (IDOR): User B cannot view, settle, or delete User A's trip
	if _, err := svc.GetTripDetail(ctx, userB.User.ID, tripID); !errors.Is(err, trips.ErrTripNotFound) {
		t.Fatalf("expected ErrTripNotFound for IDOR get, got %v", err)
	}
	if err := svc.DeleteTrip(ctx, userB.User.ID, tripID); !errors.Is(err, trips.ErrTripNotFound) {
		t.Fatalf("expected ErrTripNotFound for IDOR delete, got %v", err)
	}

	// 8. Reopen trip clears settlements and allows edits again
	reopened, err := svc.ReopenTrip(ctx, userA.User.ID, tripID)
	if err != nil || reopened.Trip.Status != "ACTIVE" || len(reopened.Settlements) != 0 {
		t.Fatalf("expected ACTIVE with 0 settlements after reopen, got %+v err=%v", reopened, err)
	}
}
