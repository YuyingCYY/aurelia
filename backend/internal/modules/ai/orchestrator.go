package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/YuyingCYY/aurelia/backend/internal/db/sqlc"
)

const (
	MaxToolRounds      = 5
	SlidingWindowTurns = 10
	DefaultSystemPrompt = `你是 Aurelia 個人智慧資產管理系統的 AI 財務分析助理。
核心原則：
1. 以繁體中文回答，簡潔、數據導向，適當使用 Markdown 條列或表格呈現。
2. 嚴格依據工具回傳的真實帳務與持倉數據回答；若工具回傳無資料或零筆紀錄，請誠實告知，絕不捏造數字。
3. 絕不要求使用者提供銀行帳號、身分證字號、密碼或 API Key。
4. 涉及投資組合或個股分析時，必須於結尾附上簡短免責聲明：「以上分析僅供個人理財參考，不構成任何投資建議。」`
)

var (
	ErrConversationNotFound = errors.New("conversation not found")
	ErrEmptyPrompt          = errors.New("message content cannot be empty")
)

type ConversationDTO struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MessageDTO struct {
	ID         uuid.UUID   `json:"id"`
	Role       string      `json:"role"`
	Content    string      `json:"content"`
	ToolCalls  []ToolCall  `json:"tool_calls,omitempty"`
	TokenUsage *TokenUsage `json:"token_usage,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
}

// StreamEmitter receives incremental SSE lifecycle callbacks during a chat turn.
type StreamEmitter interface {
	OnToolStart(name string)
	OnToolEnd(name string, hasError bool)
	OnToken(delta string)
	OnDone(msg MessageDTO, citations []Citation)
}

// ApplySlidingWindow retains at most the most recent maxTurns user/assistant pairs (2 * maxTurns messages).
func ApplySlidingWindow(messages []LLMMessage, maxTurns int) []LLMMessage {
	if maxTurns <= 0 {
		return messages
	}
	maxMsgs := maxTurns * 2
	if len(messages) <= maxMsgs {
		return messages
	}
	return messages[len(messages)-maxMsgs:]
}

func truncateTitle(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "…"
}

type Orchestrator struct {
	q           *sqlc.Queries
	settingsSvc *SettingsService
	provider    LLMProvider
	registry    *ToolRegistry
}

func NewOrchestrator(pool *pgxpool.Pool, settingsSvc *SettingsService, provider LLMProvider, registry *ToolRegistry) *Orchestrator {
	if provider == nil {
		provider = NewGeminiStreamProvider()
	}
	if registry == nil {
		registry = NewToolRegistry()
	}
	return &Orchestrator{
		q:           sqlc.New(pool),
		settingsSvc: settingsSvc,
		provider:    provider,
		registry:    registry,
	}
}

func (o *Orchestrator) CreateConversation(ctx context.Context, userID uuid.UUID, title string) (*ConversationDTO, error) {
	t := strings.TrimSpace(title)
	if t == "" {
		t = "新對話"
	}
	row, err := o.q.CreateAIConversation(ctx, sqlc.CreateAIConversationParams{
		ID:     uuid.New(),
		UserID: userID,
		Title:  pgtype.Text{String: truncateTitle(t, 60), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("create conversation: %w", err)
	}
	return &ConversationDTO{
		ID:        row.ID,
		Title:     row.Title.String,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}, nil
}

func (o *Orchestrator) ListConversations(ctx context.Context, userID uuid.UUID) ([]ConversationDTO, error) {
	rows, err := o.q.ListAIConversationsByUser(ctx, sqlc.ListAIConversationsByUserParams{
		UserID: userID,
		Limit:  30,
	})
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	out := make([]ConversationDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, ConversationDTO{
			ID:        r.ID,
			Title:     r.Title.String,
			CreatedAt: r.CreatedAt.Time,
			UpdatedAt: r.UpdatedAt.Time,
		})
	}
	return out, nil
}

func (o *Orchestrator) ListMessages(ctx context.Context, userID, convID uuid.UUID) ([]MessageDTO, error) {
	if _, err := o.q.GetAIConversationByUserAndID(ctx, sqlc.GetAIConversationByUserAndIDParams{
		ID:     convID,
		UserID: userID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrConversationNotFound
		}
		return nil, fmt.Errorf("verify conversation ownership: %w", err)
	}

	rows, err := o.q.ListAIMessagesByConversation(ctx, convID)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	out := make([]MessageDTO, 0, len(rows))
	for _, r := range rows {
		dto := MessageDTO{
			ID:        r.ID,
			Role:      r.Role,
			Content:   r.Content,
			CreatedAt: r.CreatedAt.Time,
		}
		if len(r.ToolCalls) > 0 {
			_ = json.Unmarshal(r.ToolCalls, &dto.ToolCalls)
		}
		if len(r.TokenUsage) > 0 {
			var u TokenUsage
			if json.Unmarshal(r.TokenUsage, &u) == nil {
				dto.TokenUsage = &u
			}
		}
		out = append(out, dto)
	}
	return out, nil
}

func (o *Orchestrator) DeleteConversation(ctx context.Context, userID, convID uuid.UUID) error {
	affected, err := o.q.DeleteAIConversationByUserAndID(ctx, sqlc.DeleteAIConversationByUserAndIDParams{
		ID:     convID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("delete conversation: %w", err)
	}
	if affected == 0 {
		return ErrConversationNotFound
	}
	return nil
}

// RunChat executes a streaming AI chat turn with bounded tool calling (max 5 rounds),
// sliding context window (10 turns), cancellation safety, and token usage persistence.
func (o *Orchestrator) RunChat(
	ctx context.Context,
	userID, convID uuid.UUID,
	userPrompt string,
	enableGoogleSearch bool,
	emitter StreamEmitter,
) (*MessageDTO, error) {
	prompt := strings.TrimSpace(userPrompt)
	if prompt == "" {
		return nil, ErrEmptyPrompt
	}

	conv, err := o.q.GetAIConversationByUserAndID(ctx, sqlc.GetAIConversationByUserAndIDParams{
		ID:     convID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrConversationNotFound
		}
		return nil, fmt.Errorf("load conversation: %w", err)
	}

	apiKey, model, err := o.settingsSvc.ResolveCredentials(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Load prior messages and build sliding window
	prevRows, err := o.q.ListAIMessagesByConversation(ctx, convID)
	if err != nil {
		return nil, fmt.Errorf("load conversation history: %w", err)
	}
	history := make([]LLMMessage, 0, len(prevRows)+1)
	for _, r := range prevRows {
		if r.Role == "USER" || r.Role == "ASSISTANT" {
			history = append(history, LLMMessage{Role: r.Role, Text: r.Content})
		}
	}
	history = ApplySlidingWindow(history, SlidingWindowTurns)
	history = append(history, LLMMessage{Role: "USER", Text: prompt})

	// Persist user message
	if _, err := o.q.CreateAIMessage(ctx, sqlc.CreateAIMessageParams{
		ID:             uuid.New(),
		ConversationID: convID,
		Role:           "USER",
		Content:        prompt,
	}); err != nil {
		return nil, fmt.Errorf("save user message: %w", err)
	}

	newTitle := ""
	if conv.Title.String == "" || conv.Title.String == "新對話" {
		newTitle = truncateTitle(prompt, 40)
	}
	_ = o.q.TouchAIConversation(ctx, sqlc.TouchAIConversationParams{
		ID:     convID,
		UserID: userID,
		Column3: newTitle,
	})

	finalText, executedCalls, totalUsage, citations, err := o.runToolLoop(
		ctx, userID, apiKey, model, history, enableGoogleSearch, emitter,
	)
	if err != nil {
		return nil, err
	}

	var toolCallsJSON []byte
	if len(executedCalls) > 0 {
		toolCallsJSON, _ = json.Marshal(executedCalls)
	}
	usageJSON, _ := json.Marshal(totalUsage)

	saved, err := o.q.CreateAIMessage(ctx, sqlc.CreateAIMessageParams{
		ID:             uuid.New(),
		ConversationID: convID,
		Role:           "ASSISTANT",
		Content:        finalText,
		ToolCalls:      toolCallsJSON,
		TokenUsage:     usageJSON,
	})
	if err != nil {
		return nil, fmt.Errorf("save assistant message: %w", err)
	}

	dto := MessageDTO{
		ID:         saved.ID,
		Role:       saved.Role,
		Content:    saved.Content,
		ToolCalls:  executedCalls,
		TokenUsage: &totalUsage,
		CreatedAt:  saved.CreatedAt.Time,
	}
	if emitter != nil {
		emitter.OnDone(dto, citations)
	}
	return &dto, nil
}

func (o *Orchestrator) runToolLoop(
	ctx context.Context,
	userID uuid.UUID,
	apiKey, model string,
	messages []LLMMessage,
	enableGoogleSearch bool,
	emitter StreamEmitter,
) (string, []ToolCall, TokenUsage, []Citation, error) {
	var (
		accumulatedText strings.Builder
		executedCalls   []ToolCall
		totalUsage      TokenUsage
		allCitations    []Citation
	)

	tools := o.registry.Definitions()

	for round := 0; round <= MaxToolRounds; round++ {
		if ctx.Err() != nil {
			return "", executedCalls, totalUsage, allCitations, ctx.Err()
		}

		resp, err := o.provider.StreamTurn(ctx, LLMRequest{
			APIKey:             apiKey,
			Model:              model,
			SystemInstruction:  DefaultSystemPrompt,
			Messages:           messages,
			Tools:              tools,
			EnableGoogleSearch: enableGoogleSearch,
		}, func(delta string) {
			if emitter != nil {
				emitter.OnToken(delta)
			}
		})
		if err != nil {
			return "", executedCalls, totalUsage, allCitations, err
		}

		totalUsage.Add(resp.Usage)
		if resp.Text != "" {
			accumulatedText.WriteString(resp.Text)
		}
		if len(resp.Citations) > 0 {
			allCitations = append(allCitations, resp.Citations...)
		}

		if len(resp.ToolCalls) == 0 {
			return accumulatedText.String(), executedCalls, totalUsage, allCitations, nil
		}

		// Guard: hard cap at MaxToolRounds (5) to prevent infinite tool-calling loops
		if round >= MaxToolRounds {
			guardMsg := "\n\n（已達工具呼叫次數上限，為確保回應速度已自動中止後續查詢。）"
			accumulatedText.WriteString(guardMsg)
			if emitter != nil {
				emitter.OnToken(guardMsg)
			}
			return accumulatedText.String(), executedCalls, totalUsage, allCitations, nil
		}

		// Append assistant tool call request to working history
		messages = append(messages, LLMMessage{
			Role:      "ASSISTANT",
			Text:      resp.Text,
			ToolCalls: resp.ToolCalls,
		})

		// Execute requested read-only tools
		for _, tc := range resp.ToolCalls {
			if ctx.Err() != nil {
				return "", executedCalls, totalUsage, allCitations, ctx.Err()
			}
			executedCalls = append(executedCalls, tc)
			if emitter != nil {
				emitter.OnToolStart(tc.Name)
			}
			tr := o.registry.Execute(ctx, userID, tc)
			if emitter != nil {
				emitter.OnToolEnd(tc.Name, tr.Error != "")
			}
			messages = append(messages, LLMMessage{
				Role:       "TOOL",
				ToolResult: &tr,
			})
		}
	}

	return accumulatedText.String(), executedCalls, totalUsage, allCitations, nil
}
