//go:build integration

package ai_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/ai"
	"github.com/YuyingCYY/aurelia/backend/internal/modules/auth"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/crypto"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/db"
)

type twoStepMockProvider struct {
	step int
}

func (m *twoStepMockProvider) StreamTurn(_ context.Context, _ ai.LLMRequest, onToken func(string)) (*ai.LLMResponse, error) {
	m.step++
	if m.step == 1 {
		return &ai.LLMResponse{
			ToolCalls: []ai.ToolCall{{Name: "get_mock_summary", Args: map[string]any{"month": "2026-12"}}},
			Usage:     ai.TokenUsage{PromptTokens: 50, CandidatesTokens: 15, TotalTokens: 65},
		}, nil
	}
	onToken("本月花費 ")
	onToken("12,500 TWD。")
	return &ai.LLMResponse{
		Text:  "本月花費 12,500 TWD。",
		Usage: ai.TokenUsage{PromptTokens: 80, CandidatesTokens: 20, TotalTokens: 100},
	}, nil
}

type captureEmitter struct {
	events []string
	tokens string
	done   *ai.MessageDTO
}

func (c *captureEmitter) OnToolStart(name string) { c.events = append(c.events, "tool_start:"+name) }
func (c *captureEmitter) OnToolEnd(name string, _ bool) {
	c.events = append(c.events, "tool_end:"+name)
}
func (c *captureEmitter) OnToken(delta string) { c.tokens += delta }
func (c *captureEmitter) OnDone(msg ai.MessageDTO, _ []ai.Citation) {
	c.events = append(c.events, "done")
	c.done = &msg
}

func TestAIChatIntegration_ConversationsIDORAndStreamingToolTurn(t *testing.T) {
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

	userA, err := authSvc.Register(ctx, fmt.Sprintf("chatA-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "UserA", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register userA: %v", err)
	}
	userB, err := authSvc.Register(ctx, fmt.Sprintf("chatB-%s@aurelia.test", uuid.NewString()[:8]), "Str0ngP@ssword!", "UserB", "TWD", "Asia/Taipei", auth.ClientMeta{})
	if err != nil {
		t.Fatalf("register userB: %v", err)
	}

	settingsSvc := ai.NewSettingsService(pool, cipher, nil)
	rawKey := "AIzaSyChatIntegrationKey9999"
	if _, err := settingsSvc.UpdateSettings(ctx, userA.User.ID, &rawKey, ai.ModelGemini25Flash); err != nil {
		t.Fatalf("save key: %v", err)
	}

	reg := ai.NewToolRegistry()
	reg.Register(ai.ToolDefinition{Name: "get_mock_summary"}, func(_ context.Context, uid uuid.UUID, _ map[string]any) (any, error) {
		if uid != userA.User.ID {
			t.Fatalf("tool received wrong tenant userID")
		}
		return map[string]string{"total_expense": "12500"}, nil
	})

	orch := ai.NewOrchestrator(pool, settingsSvc, &twoStepMockProvider{}, reg)

	// 1. Create conversation for User A
	conv, err := orch.CreateConversation(ctx, userA.User.ID, "新對話")
	if err != nil {
		t.Fatalf("create conversation: %v", err)
	}

	// 2. Tenant isolation (IDOR): User B cannot list messages or delete User A's conversation
	if _, err := orch.ListMessages(ctx, userB.User.ID, conv.ID); !errors.Is(err, ai.ErrConversationNotFound) {
		t.Fatalf("expected ErrConversationNotFound for User B ListMessages, got %v", err)
	}
	if err := orch.DeleteConversation(ctx, userB.User.ID, conv.ID); !errors.Is(err, ai.ErrConversationNotFound) {
		t.Fatalf("expected ErrConversationNotFound for User B DeleteConversation, got %v", err)
	}

	// 3. Execute streaming chat turn with tool call + token streaming + DB persistence
	em := &captureEmitter{}
	savedMsg, err := orch.RunChat(ctx, userA.User.ID, conv.ID, "幫我分析本月花費", false, em)
	if err != nil {
		t.Fatalf("RunChat: %v", err)
	}
	if em.tokens != "本月花費 12,500 TWD。" || savedMsg.Content != "本月花費 12,500 TWD。" {
		t.Fatalf("unexpected streamed/saved content: tokens=%q saved=%q", em.tokens, savedMsg.Content)
	}
	if savedMsg.TokenUsage == nil || savedMsg.TokenUsage.TotalTokens != 165 {
		t.Fatalf("expected accumulated 165 total tokens, got %+v", savedMsg.TokenUsage)
	}
	if len(em.events) != 3 || em.events[0] != "tool_start:get_mock_summary" || em.events[1] != "tool_end:get_mock_summary" || em.events[2] != "done" {
		t.Fatalf("unexpected SSE event sequence: %+v", em.events)
	}

	// 4. Verify persisted messages (USER + ASSISTANT)
	msgs, err := orch.ListMessages(ctx, userA.User.ID, conv.ID)
	if err != nil || len(msgs) != 2 || msgs[0].Role != "USER" || msgs[1].Role != "ASSISTANT" {
		t.Fatalf("expected 2 persisted messages (USER, ASSISTANT), got %+v err=%v", msgs, err)
	}

	// 5. Delete conversation
	if err := orch.DeleteConversation(ctx, userA.User.ID, conv.ID); err != nil {
		t.Fatalf("delete conversation: %v", err)
	}
}
