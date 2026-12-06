//go:build integration

package ai_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ai"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/cashflow"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/ledger"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/portfolio"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/wealth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

type quickActionMockProvider struct {
	lastGoogleSearch bool
}

func (m *quickActionMockProvider) StreamTurn(_ context.Context, req ai.LLMRequest, onToken func(string)) (*ai.LLMResponse, error) {
	m.lastGoogleSearch = req.EnableGoogleSearch
	text := "AI 快速分析報告完成。以上分析僅供個人理財參考，不構成任何投資建議。"
	onToken(text)
	var cites []ai.Citation
	if req.EnableGoogleSearch {
		cites = []ai.Citation{{Title: "Q4 Earnings Report", URI: "https://example.com/q4"}}
	}
	return &ai.LLMResponse{
		Text:      text,
		Usage:     ai.TokenUsage{PromptTokens: 40, CandidatesTokens: 20, TotalTokens: 60},
		Citations: cites,
	}, nil
}

func TestQuickActionsIntegration_HoldingDetailSkillAnd3SSEEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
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
	tokenMgr := auth.NewTokenManager("test-secret-32-chars-minimum-len!!")
	authSvc := auth.NewService(pool, tokenMgr, cipher)
	metaSvc := ledger.NewMetaService(pool)
	authSvc.SetOnUserRegistered(metaSvc.SeedDefaultsForUser)

	reg, err := authSvc.Register(ctx, fmt.Sprintf("qa-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "QATestUser", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	userID := reg.User.ID

	settingsSvc := ai.NewSettingsService(pool, cipher, nil)
	rawKey := "AIzaSyQuickActionTestKey8888"
	if _, err := settingsSvc.UpdateSettings(ctx, userID, &rawKey, ai.ModelGemini25Pro); err != nil {
		t.Fatalf("save ai key: %v", err)
	}

	analyticsSvc := ledger.NewAnalyticsService(pool)
	cfSvc := cashflow.NewService(pool)
	portSvc := portfolio.NewService(pool)
	wealthSvc := wealth.NewService(pool, metaSvc, portSvc)

	sym := fmt.Sprintf("QA%s", uuid.NewString()[:4])
	if _, err := portSvc.CreateTransaction(ctx, userID, portfolio.CreateStockTxInput{
		Symbol:       sym,
		Market:       "TW",
		SecurityName: "台積電測試",
		Action:       "BUY",
		Shares:       "1000",
		Price:        "950",
		Fee:          "0",
		Tax:          "0",
		Currency:     "TWD",
		TxDate:       "2026-12-01",
	}); err != nil {
		t.Fatalf("create stock tx: %v", err)
	}

	registry := ai.NewToolRegistry()
	ai.RegisterCoreSkills(registry, analyticsSvc, cfSvc, portSvc, wealthSvc)

	// 1. Verify get_holding_detail skill on held vs non-held symbol
	heldRes := registry.Execute(ctx, userID, ai.ToolCall{
		Name: ai.ToolGetHoldingDetail,
		Args: map[string]any{"symbol": sym},
	})
	if heldRes.Error != "" {
		t.Fatalf("get_holding_detail held error: %s", heldRes.Error)
	}
	if m := heldRes.Output.(map[string]any); m["has_holding"] != true {
		t.Fatalf("expected has_holding=true, got %+v", m)
	}

	unheldRes := registry.Execute(ctx, userID, ai.ToolCall{
		Name: ai.ToolGetHoldingDetail,
		Args: map[string]any{"symbol": "NONEXISTENT999"},
	})
	if unheldRes.Error != "" {
		t.Fatalf("get_holding_detail unheld error: %s", unheldRes.Error)
	}
	if m := unheldRes.Output.(map[string]any); m["has_holding"] != false {
		t.Fatalf("expected has_holding=false, got %+v", m)
	}

	// 2. Verify all 3 Quick Action SSE endpoints over Gin router
	mockProv := &quickActionMockProvider{}
	orch := ai.NewOrchestrator(pool, settingsSvc, mockProv, registry)
	router := gin.New()
	v1 := router.Group("/api/v1")
	ai.NewChatHandler(orch, nil).RegisterRoutes(v1, middleware.RequireAuth(authSvc))

	cases := []struct {
		path             string
		body             string
		wantGoogleSearch bool
		wantCitation     bool
	}{
		{"/api/v1/ai/quick-actions/stock-brief", fmt.Sprintf(`{"symbol":"%s"}`, sym), true, true},
		{"/api/v1/ai/quick-actions/expense-audit", `{"year_month":"2026-12"}`, false, false},
		{"/api/v1/ai/quick-actions/portfolio-health", `{"market":"ALL"}`, false, false},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBufferString(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+reg.AccessToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned status %d: %s", tc.path, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
			t.Fatalf("%s expected text/event-stream, got %q", tc.path, ct)
		}
		if rec.Header().Get("X-Conversation-ID") == "" {
			t.Fatalf("%s missing X-Conversation-ID header", tc.path)
		}
		if mockProv.lastGoogleSearch != tc.wantGoogleSearch {
			t.Fatalf("%s GoogleSearch=%v, want %v", tc.path, mockProv.lastGoogleSearch, tc.wantGoogleSearch)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "event: meta") || !strings.Contains(body, "event: token") || !strings.Contains(body, "event: done") {
			t.Fatalf("%s missing expected SSE events: %s", tc.path, body)
		}
		if tc.wantCitation && !strings.Contains(body, "https://example.com/q4") {
			t.Fatalf("%s expected grounding citation in SSE payload: %s", tc.path, body)
		}
	}
}
