package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestEnvelopeResponses(t *testing.T) {
	t.Run("OK", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		OK(c, gin.H{"amount": "12500.50"})

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		var env Envelope
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !env.Success || env.Error != nil {
			t.Fatalf("unexpected envelope: %+v", env)
		}
	})

	t.Run("OKWithMeta", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		OKWithMeta(c, []string{"a", "b"}, Meta{Page: 1, PageSize: 20, Total: 145})

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		var env Envelope
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !env.Success || env.Meta == nil || env.Meta.Total != 145 {
			t.Fatalf("unexpected meta envelope: %+v", env)
		}
	})

	t.Run("Fail", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)

		Fail(c, http.StatusBadRequest, CodeInvalidDateRange, "start_date 不能晚於 end_date")

		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
		}
		var env Envelope
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if env.Success || env.Error == nil || env.Error.Code != CodeInvalidDateRange {
			t.Fatalf("unexpected error envelope: %+v", env)
		}
		if env.Error.Details == nil {
			t.Fatal("expected non-nil empty details slice")
		}
	})
}
