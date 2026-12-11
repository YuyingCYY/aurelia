//go:build integration

package ai_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/ai"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/trips"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

func TestTripSkillsIntegration_EmptyAndFilteredTotalsWithNoCompanionPII(t *testing.T) {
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
	regUser, err := authSvc.Register(ctx, fmt.Sprintf("ai-trips-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "TripAIUser", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := regUser.User.ID

	tripsSvc := trips.NewService(pool)
	registry := ai.NewToolRegistry()
	ai.RegisterTripSkills(registry, tripsSvc)

	// 1. No trips -> has_data: false (anti-hallucination)
	emptyRes := registry.Execute(ctx, userID, ai.ToolCall{Name: ai.ToolGetTripsOverview})
	if emptyRes.Error != "" {
		t.Fatalf("unexpected error: %s", emptyRes.Error)
	}
	emptyMap, _ := emptyRes.Output.(map[string]any)
	if emptyMap["has_data"] != false {
		t.Fatalf("expected has_data=false when user has no trips, got %+v", emptyMap)
	}

	// 2. Create 2 trips (2026 Tokyo + 2025 Tainan) with companion names
	tokyo, err := tripsSvc.CreateTrip(ctx, userID, trips.CreateTripInput{
		Title:        "2026 東京賞楓",
		Destination:  "日本東京",
		StartDate:    "2026-11-10",
		EndDate:      "2026-11-15",
		BaseCurrency: "TWD",
		Participants: []trips.CreateParticipantInput{
			{Name: "我", IsMe: true},
			{Name: "SecretFriendName"},
		},
	})
	if err != nil {
		t.Fatalf("create tokyo trip: %v", err)
	}
	tokyoID := uuid.MustParse(tokyo.Trip.ID)
	if _, err := tripsSvc.AddExpense(ctx, userID, tokyoID, trips.AddExpenseInput{
		Title:     "飯店",
		Amount:    "10000",
		Currency:  "TWD",
		PayerID:   tokyo.Participants[0].ID,
		SplitMode: "EQUAL",
		TxDate:    "2026-11-10",
	}); err != nil {
		t.Fatalf("add tokyo expense: %v", err)
	}
	if _, err := tripsSvc.SettleTrip(ctx, userID, tokyoID); err != nil {
		t.Fatalf("settle tokyo trip: %v", err)
	}

	if _, err := tripsSvc.CreateTrip(ctx, userID, trips.CreateTripInput{
		Title:        "2025 台南美食行",
		Destination:  "台南",
		StartDate:    "2025-08-01",
		EndDate:      "2025-08-03",
		BaseCurrency: "TWD",
		Participants: []trips.CreateParticipantInput{{Name: "我", IsMe: true}},
	}); err != nil {
		t.Fatalf("create tainan trip: %v", err)
	}

	// 3. Query filtered by year=2026 -> only Tokyo returned, my_total_share=5000.0000, and no companion PII leaked
	res2026 := registry.Execute(ctx, userID, ai.ToolCall{
		Name: ai.ToolGetTripsOverview,
		Args: map[string]any{"year": "2026"},
	})
	if res2026.Error != "" {
		t.Fatalf("unexpected error: %s", res2026.Error)
	}
	rawJSON, _ := json.Marshal(res2026.Output)
	s := string(rawJSON)
	if strings.Contains(s, "SecretFriendName") {
		t.Fatalf("companion name must not leak into AI overview output: %s", s)
	}
	if !strings.Contains(s, `"trip_count":1`) || !strings.Contains(s, `"my_total_share":"5000.0000"`) {
		t.Fatalf("unexpected 2026 trip skill output: %s", s)
	}
}
