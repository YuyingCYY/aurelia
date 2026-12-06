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
