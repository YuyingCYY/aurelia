package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

const contextUserIDKey = "current_user_id"

// TokenValidator validates a bearer access token and returns the authenticated user ID.
type TokenValidator interface {
	ValidateAccessToken(tokenStr string) (uuid.UUID, error)
}

// RequireAuth enforces Bearer JWT authentication and injects current_user_id for Tenant Isolation.
func RequireAuth(validator TokenValidator) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "missing or invalid authorization header")
			c.Abort()
			return
		}

		tokenStr := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		userID, err := validator.ValidateAccessToken(tokenStr)
		if err != nil {
			httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "invalid or expired access token")
			c.Abort()
			return
		}

		c.Set(contextUserIDKey, userID)
		c.Next()
	}
}

// UserIDFromContext retrieves the authenticated user ID injected by RequireAuth.
func UserIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(contextUserIDKey)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok && id != uuid.Nil
}
