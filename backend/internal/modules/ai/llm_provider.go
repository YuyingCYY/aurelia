package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ToolDefinition describes a read-only skill exposed to Gemini Function Calling.
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ToolCall represents a single tool invocation requested by the LLM.
type ToolCall struct {
	Name             string         `json:"name"`
	Args             map[string]any `json:"args"`
	ThoughtSignature string         `json:"thought_signature,omitempty"`
}

// ToolResult holds the JSON-serializable output returned by a tool execution.
type ToolResult struct {
	Name   string `json:"name"`
	Output any    `json:"output"`
	Error  string `json:"error,omitempty"`
}

// TokenUsage tracks Gemini token consumption for auditing and UI display.
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CandidatesTokens int `json:"candidates_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func (u *TokenUsage) Add(other TokenUsage) {
	u.PromptTokens += other.PromptTokens
	u.CandidatesTokens += other.CandidatesTokens
	u.TotalTokens += other.TotalTokens
}

// LLMMessage is a provider-agnostic chat message passed to LLMProvider.
type LLMMessage struct {
	Role       string      `json:"role"` // USER | ASSISTANT | TOOL
	Text       string      `json:"text,omitempty"`
	ToolCalls  []ToolCall  `json:"tool_calls,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
}

// LLMRequest configures a single streaming turn against the LLM.
type LLMRequest struct {
	APIKey             string
	Model              string
	SystemInstruction  string
	Messages           []LLMMessage
	Tools              []ToolDefinition
	EnableGoogleSearch bool
}

// LLMResponse aggregates the streamed text, any requested tool calls, and token usage.
type LLMResponse struct {
	Text       string
	ToolCalls  []ToolCall
	Usage      TokenUsage
	Citations  []Citation
}

type Citation struct {
	Title string `json:"title"`
	URI   string `json:"uri"`
}

// LLMProvider abstracts the underlying model vendor (Gemini by default) for easy mocking and replacement.
type LLMProvider interface {
	StreamTurn(ctx context.Context, req LLMRequest, onToken func(delta string)) (*LLMResponse, error)
}

// ToolExecutor executes a registered skill on behalf of a specific authenticated user.
type ToolExecutor func(ctx context.Context, userID uuid.UUID, args map[string]any) (any, error)

type registeredTool struct {
	def  ToolDefinition
	exec ToolExecutor
}

// ToolRegistry holds all read-only financial & portfolio skills available to the AI Orchestrator.
type ToolRegistry struct {
	order []string
	tools map[string]registeredTool
}

func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		tools: make(map[string]registeredTool),
	}
}

func (r *ToolRegistry) Register(def ToolDefinition, exec ToolExecutor) {
	if _, exists := r.tools[def.Name]; !exists {
		r.order = append(r.order, def.Name)
	}
	r.tools[def.Name] = registeredTool{def: def, exec: exec}
}

func (r *ToolRegistry) Definitions() []ToolDefinition {
	out := make([]ToolDefinition, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.tools[name].def)
	}
	return out
}

func (r *ToolRegistry) Execute(ctx context.Context, userID uuid.UUID, call ToolCall) ToolResult {
	t, ok := r.tools[call.Name]
	if !ok {
		return ToolResult{
			Name:  call.Name,
			Error: fmt.Sprintf("unknown tool: %s", call.Name),
		}
	}
	out, err := t.exec(ctx, userID, call.Args)
	if err != nil {
		return ToolResult{
			Name:  call.Name,
			Error: err.Error(),
		}
	}
	return ToolResult{
		Name:   call.Name,
		Output: StripPII(out),
	}
}

// GeminiStreamProvider calls the official Google Gemini streamGenerateContent SSE endpoint.
type GeminiStreamProvider struct {
	Client  *http.Client
	BaseURL string
}

func NewGeminiStreamProvider() *GeminiStreamProvider {
	return &GeminiStreamProvider{
		Client:  &http.Client{Timeout: 90 * time.Second},
		BaseURL: "https://generativelanguage.googleapis.com",
	}
}

func (p *GeminiStreamProvider) StreamTurn(ctx context.Context, req LLMRequest, onToken func(delta string)) (*LLMResponse, error) {
	model := req.Model
	if !IsAllowedModel(model) {
		model = ModelGemini25Pro
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:streamGenerateContent?alt=sse", strings.TrimRight(p.BaseURL, "/"), model)

	payload := buildGeminiPayload(req)
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal gemini request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, ErrGeminiUnavailable
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", req.APIKey)

	resp, err := p.Client.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		slog.Warn("gemini stream request transport failed",
			slog.String("model", model),
			slog.String("error", sanitizeGeminiErrorMessage(err.Error(), req.APIKey)),
		)
		return nil, ErrGeminiUnavailable
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		geminiStatus, geminiMsg := parseGeminiAPIError(errBody, req.APIKey)
		slog.Warn("gemini stream turn rejected",
			slog.Int("status", resp.StatusCode),
			slog.String("model", model),
			slog.String("gemini_status", geminiStatus),
			slog.String("gemini_message", geminiMsg),
		)
		return nil, classifyGeminiHTTPError(resp.StatusCode, geminiStatus, geminiMsg)
	}

	return parseGeminiSSEStream(ctx, resp.Body, onToken)
}

type geminiErrorEnvelope struct {
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

func sanitizeGeminiErrorMessage(raw, apiKey string) string {
	s := strings.TrimSpace(raw)
	if apiKey != "" {
		s = strings.ReplaceAll(s, apiKey, "[REDACTED]")
	}
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}

func parseGeminiAPIError(body []byte, apiKey string) (status, message string) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return "", ""
	}
	var single geminiErrorEnvelope
	if json.Unmarshal(trimmed, &single) == nil && single.Error != nil {
		return single.Error.Status, sanitizeGeminiErrorMessage(single.Error.Message, apiKey)
	}
	var list []geminiErrorEnvelope
	if json.Unmarshal(trimmed, &list) == nil {
		for _, item := range list {
			if item.Error != nil {
				return item.Error.Status, sanitizeGeminiErrorMessage(item.Error.Message, apiKey)
			}
		}
	}
	return "", sanitizeGeminiErrorMessage(string(trimmed), apiKey)
}

func isGeminiAuthError(geminiStatus, geminiMsg string) bool {
	upperStatus := strings.ToUpper(geminiStatus)
	upperMsg := strings.ToUpper(geminiMsg)
	return strings.Contains(upperStatus, "UNAUTHENTICATED") ||
		strings.Contains(upperStatus, "PERMISSION_DENIED") ||
		strings.Contains(upperMsg, "API_KEY_INVALID") ||
		strings.Contains(upperMsg, "API KEY NOT VALID") ||
		strings.Contains(upperMsg, "INVALID API KEY")
}

func classifyGeminiHTTPError(statusCode int, geminiStatus, geminiMsg string) error {
	switch statusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrGeminiAuthFailed
	case http.StatusBadRequest:
		if isGeminiAuthError(geminiStatus, geminiMsg) {
			return ErrGeminiAuthFailed
		}
		if geminiMsg != "" {
			return fmt.Errorf("%w: %s", ErrGeminiBadRequest, geminiMsg)
		}
		return ErrGeminiBadRequest
	case http.StatusNotFound:
		if geminiMsg != "" {
			return fmt.Errorf("%w: %s", ErrGeminiModelNotFound, geminiMsg)
		}
		return ErrGeminiModelNotFound
	case http.StatusTooManyRequests:
		return ErrGeminiRateLimited
	case http.StatusServiceUnavailable:
		return ErrGeminiOverloaded
	default:
		return ErrGeminiUnavailable
	}
}

func appendContentMerged(contents []map[string]any, role string, parts []map[string]any) []map[string]any {
	if len(parts) == 0 {
		return contents
	}
	if n := len(contents); n > 0 && contents[n-1]["role"] == role {
		existingParts, _ := contents[n-1]["parts"].([]map[string]any)
		contents[n-1]["parts"] = append(existingParts, parts...)
		return contents
	}
	return append(contents, map[string]any{
		"role":  role,
		"parts": parts,
	})
}

func buildGeminiPayload(req LLMRequest) map[string]any {
	contents := make([]map[string]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		switch m.Role {
		case "USER":
			contents = appendContentMerged(contents, "user", []map[string]any{{"text": m.Text}})
		case "ASSISTANT":
			parts := make([]map[string]any, 0)
			if m.Text != "" {
				parts = append(parts, map[string]any{"text": m.Text})
			}
			for _, tc := range m.ToolCalls {
				fcPart := map[string]any{
					"functionCall": map[string]any{
						"name": tc.Name,
						"args": tc.Args,
					},
				}
				if tc.ThoughtSignature != "" {
					fcPart["thoughtSignature"] = tc.ThoughtSignature
				}
				parts = append(parts, fcPart)
			}
			// Gemini requires contents to start with a user turn; drop leading orphan model turns
			if len(contents) == 0 {
				continue
			}
			contents = appendContentMerged(contents, "model", parts)
		case "TOOL":
			if m.ToolResult != nil {
				respObj := map[string]any{"result": m.ToolResult.Output}
				if m.ToolResult.Error != "" {
					respObj = map[string]any{"error": m.ToolResult.Error}
				}
				contents = appendContentMerged(contents, "user", []map[string]any{
					{
						"functionResponse": map[string]any{
							"name":     m.ToolResult.Name,
							"response": respObj,
						},
					},
				})
			}
		}
	}

	payload := map[string]any{
		"contents": contents,
	}
	if strings.TrimSpace(req.SystemInstruction) != "" {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": req.SystemInstruction}},
		}
	}

	var tools []map[string]any
	if len(req.Tools) > 0 {
		decls := make([]map[string]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			decls = append(decls, map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"parameters":  t.Parameters,
			})
		}
		tools = append(tools, map[string]any{"functionDeclarations": decls})
	}
	if req.EnableGoogleSearch {
		tools = append(tools, map[string]any{"google_search": map[string]any{}})
	}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	return payload
}

type geminiStreamChunk struct {
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text             string `json:"text"`
				Thought          bool   `json:"thought"`
				ThoughtSignature string `json:"thoughtSignature"`
				FunctionCall     *struct {
					Name string         `json:"name"`
					Args map[string]any `json:"args"`
				} `json:"functionCall"`
			} `json:"parts"`
		} `json:"content"`
		GroundingMetadata *struct {
			GroundingChunks []struct {
				Web *struct {
					URI   string `json:"uri"`
					Title string `json:"title"`
				} `json:"web"`
			} `json:"groundingChunks"`
		} `json:"groundingMetadata"`
	} `json:"candidates"`
	UsageMetadata *struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
}

func parseGeminiSSEStream(ctx context.Context, body io.Reader, onToken func(string)) (*LLMResponse, error) {
	scanner := bufio.NewScanner(body)
	// Allow up to 1MB SSE data lines
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var textBuf strings.Builder
	res := &LLMResponse{}
	seenCitations := map[string]bool{}

	for scanner.Scan() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if raw == "" || raw == "[DONE]" {
			continue
		}

		var chunk geminiStreamChunk
		if err := json.Unmarshal([]byte(raw), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil {
			msg := sanitizeGeminiErrorMessage(chunk.Error.Message, "")
			slog.Warn("gemini stream chunk returned error",
				slog.Int("code", chunk.Error.Code),
				slog.String("gemini_status", chunk.Error.Status),
				slog.String("gemini_message", msg),
			)
			return nil, classifyGeminiHTTPError(chunk.Error.Code, chunk.Error.Status, msg)
		}

		if chunk.UsageMetadata != nil {
			res.Usage = TokenUsage{
				PromptTokens:     chunk.UsageMetadata.PromptTokenCount,
				CandidatesTokens: chunk.UsageMetadata.CandidatesTokenCount,
				TotalTokens:      chunk.UsageMetadata.TotalTokenCount,
			}
		}

		for _, cand := range chunk.Candidates {
			for _, part := range cand.Content.Parts {
				if part.Thought {
					continue
				}
				if part.Text != "" {
					textBuf.WriteString(part.Text)
					if onToken != nil {
						onToken(part.Text)
					}
				}
				if part.FunctionCall != nil && part.FunctionCall.Name != "" {
					args := part.FunctionCall.Args
					if args == nil {
						args = map[string]any{}
					}
					res.ToolCalls = append(res.ToolCalls, ToolCall{
						Name:             part.FunctionCall.Name,
						Args:             args,
						ThoughtSignature: part.ThoughtSignature,
					})
				}
			}
			if cand.GroundingMetadata != nil {
				for _, gc := range cand.GroundingMetadata.GroundingChunks {
					if gc.Web != nil && gc.Web.URI != "" && !seenCitations[gc.Web.URI] {
						seenCitations[gc.Web.URI] = true
						res.Citations = append(res.Citations, Citation{
							Title: gc.Web.Title,
							URI:   gc.Web.URI,
						})
					}
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("read gemini stream: %w", err)
	}

	res.Text = textBuf.String()
	return res, nil
}
