package ledger

import (
	"github.com/gin-gonic/gin"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

type AnalyticsHandler struct {
	svc *AnalyticsService
}

func NewAnalyticsHandler(svc *AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

func (h *AnalyticsHandler) RegisterRoutes(v1 *gin.RouterGroup, authMW gin.HandlerFunc) {
	analytics := v1.Group("/analytics", authMW)
	analytics.GET("/expenses", h.GetExpenseAnalytics)
}

func (h *AnalyticsHandler) GetExpenseAnalytics(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	res, err := h.svc.GetExpenseAnalytics(
		c.Request.Context(),
		uid,
		c.Query("year_month"),
		c.Query("start_date"),
		c.Query("end_date"),
	)
	if err != nil {
		handleTxError(c, err, "failed to compute expense analytics")
		return
	}
	httpx.OK(c, res)
}
