package ai

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

type SettingsHandler struct {
	svc *SettingsService
}

func NewSettingsHandler(svc *SettingsService) *SettingsHandler {
	return &SettingsHandler{svc: svc}
}

func (h *SettingsHandler) RegisterRoutes(v1 *gin.RouterGroup, authMW gin.HandlerFunc) {
	g := v1.Group("/settings/ai", authMW)
	g.GET("", h.getSettings)
	g.GET("/models", h.listModels)
	g.PUT("", h.updateSettings)
	g.DELETE("/key", h.deleteAPIKey)
	g.POST("/test", h.testConnection)
}

func (h *SettingsHandler) listModels(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	res, err := h.svc.ListAvailableModels(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to load available AI models")
		return
	}
	httpx.OK(c, res)
}

func (h *SettingsHandler) getSettings(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	dto, err := h.svc.GetSettings(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to load AI settings")
		return
	}
	httpx.OK(c, dto)
}

type updateAISettingsRequest struct {
	APIKey         *string `json:"api_key"`
	PreferredModel string  `json:"preferred_model"`
}

func (h *SettingsHandler) updateSettings(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	var req updateAISettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid request payload")
		return
	}
	dto, err := h.svc.UpdateSettings(c.Request.Context(), userID, req.APIKey, req.PreferredModel)
	if err != nil {
		if errors.Is(err, ErrInvalidModel) || errors.Is(err, ErrInvalidAPIKey) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to update AI settings")
		return
	}
	httpx.OK(c, dto)
}

func (h *SettingsHandler) deleteAPIKey(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	if err := h.svc.DeleteAPIKey(c.Request.Context(), userID); err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to remove Gemini API key")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

type testAIConnectionRequest struct {
	APIKey string `json:"api_key"`
	Model  string `json:"model"`
}

func (h *SettingsHandler) testConnection(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	var req testAIConnectionRequest
	_ = c.ShouldBindJSON(&req) // optional body: empty body tests stored key

	res, err := h.svc.TestConnection(c.Request.Context(), userID, req.APIKey, req.Model)
	if err != nil {
		switch {
		case errors.Is(err, ErrAPIKeyNotConfigured):
			httpx.Fail(c, http.StatusBadRequest, "AI_KEY_NOT_CONFIGURED", "請先設定 Gemini API Key 後再進行測試。")
		case errors.Is(err, ErrInvalidModel):
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		case errors.Is(err, ErrGeminiAuthFailed):
			httpx.Fail(c, http.StatusBadRequest, "AI_KEY_INVALID", "Gemini API Key 驗證失敗，請確認金鑰是否正確且已啟用 Generative Language API。")
		case errors.Is(err, ErrGeminiModelNotFound):
			httpx.Fail(c, http.StatusBadRequest, "AI_MODEL_NOT_FOUND", "所選的 Gemini 模型目前無法使用或已停用，請切換其他模型後再試。")
		case errors.Is(err, ErrGeminiRateLimited):
			httpx.Fail(c, http.StatusTooManyRequests, httpx.CodeRateLimited, "Gemini API 配額已達上限，請稍後再試。")
		default:
			httpx.Fail(c, http.StatusBadGateway, httpx.CodeServiceUnavail, "目前無法連線至 Google Gemini API，請稍後再試。")
		}
		return
	}
	httpx.OK(c, res)
}
