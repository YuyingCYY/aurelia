package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

const (
	aiRateLimitPerMin = 20
	aiRateLimitWindow = time.Minute
)

type ChatHandler struct {
	orch *Orchestrator
	rdb  *redis.Client
}

func NewChatHandler(orch *Orchestrator, rdb *redis.Client) *ChatHandler {
	return &ChatHandler{orch: orch, rdb: rdb}
}

func (h *ChatHandler) RegisterRoutes(v1 *gin.RouterGroup, authMW gin.HandlerFunc) {
	g := v1.Group("/ai/conversations", authMW)
	g.GET("", h.listConversations)
	g.POST("", h.createConversation)
	g.GET("/:id/messages", h.listMessages)
	g.DELETE("/:id", h.deleteConversation)
	g.POST("/:id/chat", h.streamChat)

	qa := v1.Group("/ai/quick-actions", authMW)
	qa.POST("/stock-brief", h.quickStockBrief)
	qa.POST("/expense-audit", h.quickExpenseAudit)
	qa.POST("/portfolio-health", h.quickPortfolioHealth)
}

func (h *ChatHandler) listConversations(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	items, err := h.orch.ListConversations(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list conversations")
		return
	}
	httpx.OK(c, items)
}

type createConversationReq struct {
	Title string `json:"title"`
}

func (h *ChatHandler) createConversation(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	var req createConversationReq
	_ = c.ShouldBindJSON(&req)
	conv, err := h.orch.CreateConversation(c.Request.Context(), userID, req.Title)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to create conversation")
		return
	}
	httpx.Created(c, conv)
}

func (h *ChatHandler) listMessages(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	convID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid conversation id")
		return
	}
	msgs, err := h.orch.ListMessages(c.Request.Context(), userID, convID)
	if err != nil {
		if errors.Is(err, ErrConversationNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "conversation not found")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list messages")
		return
	}
	httpx.OK(c, msgs)
}

func (h *ChatHandler) deleteConversation(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	convID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid conversation id")
		return
	}
	if err := h.orch.DeleteConversation(c.Request.Context(), userID, convID); err != nil {
		if errors.Is(err, ErrConversationNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "conversation not found")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to delete conversation")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

type chatStreamReq struct {
	Content            string `json:"content" binding:"required"`
	EnableGoogleSearch bool   `json:"enable_google_search"`
}

func (h *ChatHandler) allowAIRateLimit(c *gin.Context, userID uuid.UUID) bool {
	if h.rdb == nil {
		return true
	}
	key := fmt.Sprintf("rl:ai:%s", userID.String())
	count, err := h.rdb.Incr(c.Request.Context(), key).Result()
	if err != nil {
		return true // fail open if Redis is temporarily unavailable
	}
	if count == 1 {
		_ = h.rdb.Expire(c.Request.Context(), key, aiRateLimitWindow).Err()
	}
	return count <= aiRateLimitPerMin
}

type sseWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

func (s *sseWriter) send(event string, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, raw)
	if s.flusher != nil {
		s.flusher.Flush()
	}
}

func (s *sseWriter) OnToolStart(name string) {
	s.send("tool_start", map[string]any{"tool": name})
}

func (s *sseWriter) OnToolEnd(name string, hasError bool) {
	s.send("tool_end", map[string]any{"tool": name, "has_error": hasError})
}

func (s *sseWriter) OnToken(delta string) {
	s.send("token", map[string]any{"text": delta})
}

func (s *sseWriter) OnDone(msg MessageDTO, citations []Citation) {
	s.send("done", map[string]any{
		"message":   msg,
		"citations": citations,
	})
}

func (h *ChatHandler) streamChat(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	if !h.allowAIRateLimit(c, userID) {
		httpx.Fail(c, http.StatusTooManyRequests, httpx.CodeRateLimited, "AI 請求過於頻繁，請稍候一分鐘再試。")
		return
	}

	convID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid conversation id")
		return
	}

	var req chatStreamReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "message content is required")
		return
	}

	// Set SSE headers before streaming
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, _ := c.Writer.(http.Flusher)
	emitter := &sseWriter{w: c.Writer, flusher: flusher}
	if flusher != nil {
		flusher.Flush()
	}

	_, err = h.orch.RunChat(c.Request.Context(), userID, convID, req.Content, req.EnableGoogleSearch, emitter)
	if err != nil {
		if c.Request.Context().Err() != nil {
			return // client aborted stream cleanly
		}
		h.emitStreamError(emitter, err)
	}
}

func (h *ChatHandler) emitStreamError(emitter *sseWriter, err error) {
	code := "AI_ERROR"
	msg := "AI 回覆過程發生錯誤，請稍後再試。"
	switch {
	case errors.Is(err, ErrAPIKeyNotConfigured):
		code = "AI_KEY_NOT_CONFIGURED"
		msg = "請先前往「設定 → AI 助理」綁定您的 Gemini API Key。"
	case errors.Is(err, ErrGeminiAuthFailed):
		code = "AI_KEY_INVALID"
		msg = "Gemini API Key 驗證失敗，請至設定頁檢查金鑰。"
	case errors.Is(err, ErrGeminiModelNotFound):
		code = "AI_MODEL_NOT_FOUND"
		msg = "所選的 Gemini 模型目前無法使用或已停用，請前往「設定 → AI 助理」切換其他模型。"
	case errors.Is(err, ErrGeminiBadRequest):
		code = "AI_BAD_REQUEST"
		msg = "Gemini API 拒絕本次請求參數，請開新對話或切換模型後再試。"
	case errors.Is(err, ErrGeminiRateLimited):
		code = httpx.CodeRateLimited
		msg = "Gemini API 配額已達上限，請稍後再試。"
	case errors.Is(err, ErrGeminiOverloaded):
		code = "AI_OVERLOADED"
		msg = "Google Gemini 服務目前負載過高，請稍候幾秒再試。"
	case errors.Is(err, ErrGeminiUnavailable):
		code = "AI_UNAVAILABLE"
		msg = "無法連線至 Google Gemini 服務，請確認網路狀態或稍後再試。"
	case errors.Is(err, ErrConversationNotFound):
		code = httpx.CodeNotFound
		msg = "找不到指定的對話。"
	}
	slog.Warn("ai chat stream failed", slog.String("code", code), slog.Any("error", err))
	emitter.send("error", map[string]any{"code": code, "message": msg})
}
