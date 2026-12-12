package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestApplySlidingWindow_RetainsLatest10Turns(t *testing.T) {
	msgs := make([]LLMMessage, 30)
	for i := range msgs {
		role := "USER"
		if i%2 == 1 {
			role = "ASSISTANT"
		}
		msgs[i] = LLMMessage{Role: role, Text: fmt.Sprintf("msg-%d", i)}
	}

	window := ApplySlidingWindow(msgs, SlidingWindowTurns)
	if len(window) != 20 {
		t.Fatalf("expected 20 messages (10 turns), got %d", len(window))
	}
	if window[0].Text != "msg-10" || window[19].Text != "msg-29" {
		t.Fatalf("unexpected window bounds: first=%s last=%s", window[0].Text, window[19].Text)
	}
}

type loopingMockProvider struct {
	calls int
}

func (m *loopingMockProvider) StreamTurn(ctx context.Context, _ LLMRequest, _ func(string)) (*LLMResponse, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	m.calls++
	return &LLMResponse{
		ToolCalls: []ToolCall{{Name: "noop_tool", Args: map[string]any{}}},
		Usage:     TokenUsage{PromptTokens: 10, CandidatesTokens: 5, TotalTokens: 15},
	}, nil
}

type recordingEmitter struct {
	toolStarts []string
	toolEnds   []string
	tokens     []string
}

func (e *recordingEmitter) OnToolStart(name string)        { e.toolStarts = append(e.toolStarts, name) }
func (e *recordingEmitter) OnToolEnd(name string, _ bool)  { e.toolEnds = append(e.toolEnds, name) }
func (e *recordingEmitter) OnToken(delta string)           { e.tokens = append(e.tokens, delta) }
func (e *recordingEmitter) OnDone(MessageDTO, []Citation)  {}

func TestRunToolLoop_HardCapsAt5Rounds(t *testing.T) {
	reg := NewToolRegistry()
	reg.Register(ToolDefinition{Name: "noop_tool"}, func(_ context.Context, _ uuid.UUID, _ map[string]any) (any, error) {
		return map[string]string{"ok": "true"}, nil
	})

	mock := &loopingMockProvider{}
	orch := &Orchestrator{
		provider: mock,
		registry: reg,
	}
	emitter := &recordingEmitter{}

	text, executed, usage, _, err := orch.runToolLoop(
		context.Background(),
		uuid.New(),
		"fake-key",
		ModelGemini25Pro,
		[]LLMMessage{{Role: "USER", Text: "loop forever"}},
		false,
		emitter,
	)
	if err != nil {
		t.Fatalf("expected graceful termination at cap, got err=%v", err)
	}
	if len(executed) != MaxToolRounds {
		t.Fatalf("expected exactly %d tool executions, got %d", MaxToolRounds, len(executed))
	}
	if mock.calls != MaxToolRounds+1 {
		t.Fatalf("expected %d provider calls (initial + %d rounds), got %d", MaxToolRounds+1, MaxToolRounds, mock.calls)
	}
	if !strings.Contains(text, "已達工具呼叫次數上限") {
		t.Fatalf("expected safety guard message in output, got %q", text)
	}
	if usage.TotalTokens != (MaxToolRounds+1)*15 {
		t.Fatalf("unexpected accumulated tokens: %+v", usage)
	}
}

func TestRunToolLoop_RespectsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // simulate aborted SSE client before turn starts

	mock := &loopingMockProvider{}
	orch := &Orchestrator{
		provider: mock,
		registry: NewToolRegistry(),
	}

	_, _, _, _, err := orch.runToolLoop(
		ctx,
		uuid.New(),
		"fake-key",
		ModelGemini25Pro,
		[]LLMMessage{{Role: "USER", Text: "hello"}},
		false,
		nil,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if mock.calls != 0 {
		t.Fatalf("provider should not be called after context cancellation, got %d calls", mock.calls)
	}
}

func TestParseGeminiSSEStream_TextToolCallsAndUsage(t *testing.T) {
	sseBody := strings.Join([]string{
		`data: {"candidates":[{"content":{"parts":[{"text":"您好，"}]}}]}`,
		`data: {"candidates":[{"content":{"parts":[{"text":"這是您的分析。"}]},"groundingMetadata":{"groundingChunks":[{"web":{"uri":"https://example.com/news","title":"TSMC Earnings"}}]}}],"usageMetadata":{"promptTokenCount":120,"candidatesTokenCount":45,"totalTokenCount":165}}`,
		`data: [DONE]`,
	}, "\n")

	var streamed strings.Builder
	res, err := parseGeminiSSEStream(context.Background(), strings.NewReader(sseBody), func(delta string) {
		streamed.WriteString(delta)
	})
	if err != nil {
		t.Fatalf("parseGeminiSSEStream: %v", err)
	}
	if res.Text != "您好，這是您的分析。" || streamed.String() != "您好，這是您的分析。" {
		t.Fatalf("unexpected text: %q", res.Text)
	}
	if res.Usage.TotalTokens != 165 || res.Usage.PromptTokens != 120 || res.Usage.CandidatesTokens != 45 {
		t.Fatalf("unexpected usage: %+v", res.Usage)
	}
	if len(res.Citations) != 1 || res.Citations[0].URI != "https://example.com/news" {
		t.Fatalf("unexpected citations: %+v", res.Citations)
	}
}

func TestParseGeminiSSEStream_SkipsThoughtAndCapturesSignatureAndErrorChunk(t *testing.T) {
	sseBody := strings.Join([]string{
		`data: {"candidates":[{"content":{"parts":[{"text":"internal thinking...","thought":true},{"text":"最終回答"}]}}]}`,
		`data: {"candidates":[{"content":{"parts":[{"functionCall":{"name":"get_stock_portfolio","args":{"market":"ALL"}},"thoughtSignature":"sig-abc-123"}]}}]}`,
		`data: [DONE]`,
	}, "\n")

	var streamed strings.Builder
	res, err := parseGeminiSSEStream(context.Background(), strings.NewReader(sseBody), func(delta string) {
		streamed.WriteString(delta)
	})
	if err != nil {
		t.Fatalf("parseGeminiSSEStream: %v", err)
	}
	if res.Text != "最終回答" || streamed.String() != "最終回答" {
		t.Fatalf("expected thought part to be excluded, got text=%q streamed=%q", res.Text, streamed.String())
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].ThoughtSignature != "sig-abc-123" {
		t.Fatalf("expected thoughtSignature preserved, got %+v", res.ToolCalls)
	}

	errSSE := `data: {"error":{"code":404,"message":"models/gemini-2.5-pro is not found","status":"NOT_FOUND"}}` + "\n"
	_, err = parseGeminiSSEStream(context.Background(), strings.NewReader(errSSE), nil)
	if !errors.Is(err, ErrGeminiModelNotFound) {
		t.Fatalf("expected ErrGeminiModelNotFound, got %v", err)
	}
}

func TestBuildGeminiPayload_MergesConsecutiveSameRoleAndPreservesThoughtSignature(t *testing.T) {
	payload := buildGeminiPayload(LLMRequest{
		Messages: []LLMMessage{
			{Role: "ASSISTANT", Text: "orphan model turn"},
			{Role: "USER", Text: "嗨"},
			{Role: "USER", Text: "你好"},
			{Role: "ASSISTANT", ToolCalls: []ToolCall{{Name: "get_trips_overview", Args: map[string]any{}, ThoughtSignature: "sig-xyz"}}},
			{Role: "TOOL", ToolResult: &ToolResult{Name: "get_trips_overview", Output: map[string]any{"has_data": false}}},
		},
	})
	contents, ok := payload["contents"].([]map[string]any)
	if !ok {
		t.Fatalf("contents missing or wrong type")
	}
	if len(contents) != 3 {
		t.Fatalf("expected 3 merged contents (user, model, user), got %d: %+v", len(contents), contents)
	}
	if contents[0]["role"] != "user" {
		t.Fatalf("expected first role=user, got %v", contents[0]["role"])
	}
	userParts, _ := contents[0]["parts"].([]map[string]any)
	if len(userParts) != 2 {
		t.Fatalf("expected 2 merged user parts, got %d", len(userParts))
	}
	modelParts, _ := contents[1]["parts"].([]map[string]any)
	if len(modelParts) != 1 || modelParts[0]["thoughtSignature"] != "sig-xyz" {
		t.Fatalf("expected thoughtSignature preserved on functionCall part, got %+v", modelParts)
	}
}

func TestClassifyGeminiHTTPError_AndRedaction(t *testing.T) {
	const secret = "AIzaSySecretKey123456"
	body := []byte(`[{"error":{"code":400,"message":"API key not valid: ` + secret + `","status":"INVALID_ARGUMENT"}}]`)
	status, msg := parseGeminiAPIError(body, secret)
	if status != "INVALID_ARGUMENT" {
		t.Fatalf("unexpected status: %q", status)
	}
	if strings.Contains(msg, secret) {
		t.Fatalf("API key leaked in sanitized message: %q", msg)
	}
	if err := classifyGeminiHTTPError(400, status, msg); !errors.Is(err, ErrGeminiAuthFailed) {
		t.Fatalf("expected ErrGeminiAuthFailed for invalid key 400, got %v", err)
	}

	nonAuth400 := classifyGeminiHTTPError(400, "INVALID_ARGUMENT", "tools schema invalid")
	if !errors.Is(nonAuth400, ErrGeminiBadRequest) {
		t.Fatalf("expected ErrGeminiBadRequest for schema 400, got %v", nonAuth400)
	}
	if err := classifyGeminiHTTPError(404, "NOT_FOUND", "model not found"); !errors.Is(err, ErrGeminiModelNotFound) {
		t.Fatalf("expected ErrGeminiModelNotFound, got %v", err)
	}
	if err := classifyGeminiHTTPError(503, "UNAVAILABLE", "overloaded"); !errors.Is(err, ErrGeminiOverloaded) {
		t.Fatalf("expected ErrGeminiOverloaded, got %v", err)
	}
}
