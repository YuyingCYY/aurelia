package notify

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup, authMW gin.HandlerFunc) {
	g := v1.Group("/settings/notifications", authMW)
	g.GET("", h.list)
	g.POST("", h.create)
	g.PUT("/:id", h.update)
	g.DELETE("/:id", h.delete)
	g.POST("/:id/test", h.test)
}

func (h *Handler) list(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	items, err := h.svc.ListChannels(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to load notification channels")
		return
	}
	httpx.OK(c, items)
}

func (h *Handler) create(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	var req CreateChannelInput
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid request payload")
		return
	}
	dto, err := h.svc.CreateChannel(c.Request.Context(), userID, req)
	if err != nil {
		if errors.Is(err, ErrInvalidChannelType) || errors.Is(err, ErrInvalidConfig) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to create notification channel")
		return
	}
	httpx.Created(c, dto)
}

func (h *Handler) update(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	chID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid channel id")
		return
	}
	var req UpdateChannelInput
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid request payload")
		return
	}
	dto, err := h.svc.UpdateChannel(c.Request.Context(), userID, chID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrChannelNotFound):
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "notification channel not found")
		case errors.Is(err, ErrInvalidConfig):
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		default:
			httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to update notification channel")
		}
		return
	}
	httpx.OK(c, dto)
}

func (h *Handler) delete(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	chID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid channel id")
		return
	}
	if err := h.svc.DeleteChannel(c.Request.Context(), userID, chID); err != nil {
		if errors.Is(err, ErrChannelNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "notification channel not found")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to delete notification channel")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) test(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	chID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid channel id")
		return
	}
	if err := h.svc.TestChannel(c.Request.Context(), userID, chID); err != nil {
		switch {
		case errors.Is(err, ErrChannelNotFound):
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "notification channel not found")
		case errors.Is(err, ErrDeliveryFailed):
			httpx.Fail(c, http.StatusBadGateway, "NOTIFICATION_DELIVERY_FAILED", "發送測試通知失敗，請檢查 Webhook URL / Token 設定與網路連線。")
		default:
			httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to send test notification")
		}
		return
	}
	httpx.OK(c, gin.H{"sent": true, "message": "測試通知已成功發送。"})
}
