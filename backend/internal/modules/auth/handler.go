package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

const RefreshCookieName = "aurelia_refresh_token"

type Handler struct {
	svc          *Service
	cookieSecure bool
}

func NewHandler(svc *Service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

// RegisterRoutes mounts public and protected /api/v1/auth endpoints.
func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup, rdb *redis.Client) {
	authGroup := v1.Group("/auth")

	loginLimit := middleware.RateLimit(rdb, "auth_login", 10, 5*time.Minute)
	authGroup.POST("/register", loginLimit, h.Register)
	authGroup.POST("/login", loginLimit, h.Login)
	authGroup.POST("/login/2fa", loginLimit, h.Login2FA)
	authGroup.POST("/refresh", h.Refresh)
	authGroup.POST("/logout", h.Logout)

	protected := authGroup.Group("")
	protected.Use(middleware.RequireAuth(h.svc))
	protected.GET("/me", h.Me)
	protected.GET("/sessions", h.ListSessions)
	protected.DELETE("/sessions/:id", h.RevokeSession)
	protected.POST("/2fa/setup", h.Setup2FA)
	protected.POST("/2fa/verify", h.Verify2FA)
	protected.POST("/2fa/disable", h.Disable2FA)
}

type registerReq struct {
	Email        string `json:"email" binding:"required,email"`
	Password     string `json:"password" binding:"required,min=8"`
	DisplayName  string `json:"display_name" binding:"required,min=1,max=100"`
	BaseCurrency string `json:"base_currency"`
	Timezone     string `json:"timezone"`
}

func (h *Handler) Register(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	res, err := h.svc.Register(c.Request.Context(), req.Email, req.Password, req.DisplayName, req.BaseCurrency, req.Timezone, clientMeta(c))
	if err != nil {
		if errors.Is(err, ErrEmailExists) {
			httpx.Fail(c, http.StatusConflict, httpx.CodeConflict, "email already registered")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to register user")
		return
	}
	h.setRefreshCookie(c, res.RefreshToken)
	httpx.Created(c, res)
}

type loginReq struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *Handler) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	res, err := h.svc.Login(c.Request.Context(), req.Email, req.Password, clientMeta(c))
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "invalid email or password")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "login failed")
		return
	}
	if res.RefreshToken != "" {
		h.setRefreshCookie(c, res.RefreshToken)
	}
	httpx.OK(c, res)
}

type login2FAReq struct {
	ChallengeToken string `json:"challenge_token" binding:"required"`
	Code           string `json:"code" binding:"required"`
}

func (h *Handler) Login2FA(c *gin.Context) {
	var req login2FAReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	res, err := h.svc.Login2FA(c.Request.Context(), req.ChallengeToken, req.Code, clientMeta(c))
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidToken):
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "invalid or expired challenge token")
		case errors.Is(err, ErrInvalidTOTP):
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "invalid 2FA or recovery code")
		default:
			httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "2FA verification failed")
		}
		return
	}
	h.setRefreshCookie(c, res.RefreshToken)
	httpx.OK(c, res)
}

func (h *Handler) Refresh(c *gin.Context) {
	rawCookie, err := c.Cookie(RefreshCookieName)
	if err != nil || rawCookie == "" {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "missing refresh token")
		return
	}
	res, err := h.svc.Refresh(c.Request.Context(), rawCookie, clientMeta(c))
	if err != nil {
		h.clearRefreshCookie(c)
		if errors.Is(err, ErrTokenReuseDetected) {
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "refresh token reuse detected; all sessions revoked")
			return
		}
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "invalid or expired refresh token")
		return
	}
	h.setRefreshCookie(c, res.RefreshToken)
	httpx.OK(c, res)
}

func (h *Handler) Logout(c *gin.Context) {
	rawCookie, _ := c.Cookie(RefreshCookieName)
	_ = h.svc.Logout(c.Request.Context(), rawCookie, uuid.NullUUID{}, clientMeta(c))
	h.clearRefreshCookie(c)
	httpx.OK(c, gin.H{"logged_out": true})
}

func (h *Handler) Me(c *gin.Context) {
	userID, _ := middleware.UserIDFromContext(c)
	user, err := h.svc.GetMe(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "user not found")
		return
	}
	httpx.OK(c, user)
}

func (h *Handler) ListSessions(c *gin.Context) {
	userID, _ := middleware.UserIDFromContext(c)
	sessions, err := h.svc.ListSessions(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list sessions")
		return
	}
	httpx.OK(c, sessions)
}

func (h *Handler) RevokeSession(c *gin.Context) {
	userID, _ := middleware.UserIDFromContext(c)
	sessionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid session id")
		return
	}
	if err := h.svc.RevokeSession(c.Request.Context(), userID, sessionID); err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "session not found")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to revoke session")
		return
	}
	httpx.OK(c, gin.H{"revoked": true})
}

func (h *Handler) Setup2FA(c *gin.Context) {
	userID, _ := middleware.UserIDFromContext(c)
	res, err := h.svc.Setup2FA(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, ErrTOTPAlreadyEnabled) {
			httpx.Fail(c, http.StatusConflict, httpx.CodeConflict, "2FA is already enabled")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to setup 2FA")
		return
	}
	httpx.OK(c, res)
}

type verify2FAReq struct {
	Code string `json:"code" binding:"required"`
}

func (h *Handler) Verify2FA(c *gin.Context) {
	userID, _ := middleware.UserIDFromContext(c)
	var req verify2FAReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	codes, err := h.svc.Verify2FA(c.Request.Context(), userID, req.Code, clientMeta(c))
	if err != nil {
		if errors.Is(err, ErrInvalidTOTP) || errors.Is(err, ErrTOTPNotConfigured) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to verify 2FA")
		return
	}
	httpx.OK(c, gin.H{"enabled": true, "recovery_codes": codes})
}

type disable2FAReq struct {
	Password string `json:"password" binding:"required"`
}

func (h *Handler) Disable2FA(c *gin.Context) {
	userID, _ := middleware.UserIDFromContext(c)
	var req disable2FAReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	if err := h.svc.Disable2FA(c.Request.Context(), userID, req.Password, clientMeta(c)); err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "invalid password")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to disable 2FA")
		return
	}
	httpx.OK(c, gin.H{"enabled": false})
}

func (h *Handler) setRefreshCookie(c *gin.Context, token string) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(RefreshCookieName, token, int(RefreshTokenTTL.Seconds()), "/api/v1/auth", "", h.cookieSecure, true)
}

func (h *Handler) clearRefreshCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(RefreshCookieName, "", -1, "/api/v1/auth", "", h.cookieSecure, true)
}

func clientMeta(c *gin.Context) ClientMeta {
	return ClientMeta{
		IPAddress: c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	}
}
