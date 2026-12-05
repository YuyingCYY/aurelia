package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type stubValidator struct {
	userID uuid.UUID
	err    error
}

func (s stubValidator) ValidateAccessToken(string) (uuid.UUID, error) {
	return s.userID, s.err
}

func TestRequireAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	wantUID := uuid.New()

	t.Run("missing bearer header returns 401", func(t *testing.T) {
		r := gin.New()
		r.GET("/me", RequireAuth(stubValidator{userID: wantUID}), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})

	t.Run("invalid token returns 401", func(t *testing.T) {
		r := gin.New()
		r.GET("/me", RequireAuth(stubValidator{err: errors.New("expired")}), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer bad-token")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})

	t.Run("valid token injects user_id into context", func(t *testing.T) {
		var gotUID uuid.UUID
		r := gin.New()
		r.GET("/me", RequireAuth(stubValidator{userID: wantUID}), func(c *gin.Context) {
			id, ok := UserIDFromContext(c)
			if !ok {
				t.Error("expected user_id in context")
			}
			gotUID = id
			c.Status(http.StatusOK)
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer good-token")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || gotUID != wantUID {
			t.Fatalf("status=%d gotUID=%s want=%s", w.Code, gotUID, wantUID)
		}
	})
}
