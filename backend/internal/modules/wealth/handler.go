package wealth

import (
	"errors"
	"net/http"
	"strconv"
	"time"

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
	dash := v1.Group("/dashboard", authMW)
	dash.GET("/net-worth", h.getDashboardNetWorth)
	dash.POST("/net-worth/snapshot", h.takeSnapshotNow)

	budgets := v1.Group("/budgets", authMW)
	budgets.GET("", h.listBudgets)
	budgets.POST("", h.upsertBudget)
	budgets.DELETE("/:id", h.deleteBudget)

	goals := v1.Group("/goals", authMW)
	goals.GET("", h.listGoals)
	goals.POST("", h.createGoal)
	goals.PUT("/:id", h.updateGoal)
	goals.DELETE("/:id", h.deleteGoal)

	reports := v1.Group("/reports", authMW)
	reports.GET("/annual", h.getAnnualReport)
}

func (h *Handler) getDashboardNetWorth(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	days := 30
	if raw := c.Query("days"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			days = parsed
		}
	}
	yearMonth := c.Query("year_month")

	data, err := h.svc.GetDashboardNetWorth(c.Request.Context(), userID, days, yearMonth)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to load net worth dashboard")
		return
	}
	httpx.OK(c, data)
}

func (h *Handler) takeSnapshotNow(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	baseCurrency, err := h.svc.getUserBaseCurrency(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to load user profile")
		return
	}
	loc, _ := time.LoadLocation("Asia/Taipei")
	if loc == nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	snap, err := h.svc.TakeSnapshotForUser(c.Request.Context(), userID, baseCurrency, time.Now().In(loc))
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to take net worth snapshot")
		return
	}
	httpx.OK(c, snap)
}

func (h *Handler) listBudgets(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	items, err := h.svc.ListBudgets(c.Request.Context(), userID, c.Query("year_month"))
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list budgets")
		return
	}
	httpx.OK(c, items)
}

type upsertBudgetRequest struct {
	CategoryID     *string `json:"category_id"`
	Amount         string  `json:"amount" binding:"required"`
	Currency       string  `json:"currency"`
	AlertThreshold int16   `json:"alert_threshold"`
}

func (h *Handler) upsertBudget(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	var req upsertBudgetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	var catID *uuid.UUID
	if req.CategoryID != nil && *req.CategoryID != "" {
		parsed, err := uuid.Parse(*req.CategoryID)
		if err != nil {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid category_id")
			return
		}
		catID = &parsed
	}

	dto, err := h.svc.UpsertBudget(c.Request.Context(), userID, UpsertBudgetInput{
		CategoryID:     catID,
		Amount:         req.Amount,
		Currency:       req.Currency,
		AlertThreshold: req.AlertThreshold,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to save budget")
		return
	}
	httpx.OK(c, dto)
}

func (h *Handler) deleteBudget(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid budget id")
		return
	}
	if err := h.svc.DeleteBudget(c.Request.Context(), userID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "budget not found")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to delete budget")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) listGoals(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	ov, err := h.svc.ListGoalsOverview(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to load financial goals")
		return
	}
	httpx.OK(c, ov)
}

type upsertGoalReq struct {
	Name            string  `json:"name" binding:"required"`
	Category        string  `json:"category"`
	TargetAmount    string  `json:"target_amount" binding:"required"`
	CurrentAmount   string  `json:"current_amount"`
	LinkedAccountID *string `json:"linked_account_id"`
	Currency        string  `json:"currency"`
	TargetDate      string  `json:"target_date"`
}

func parseGoalReq(c *gin.Context) (*UpsertGoalInput, bool) {
	var req upsertGoalReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return nil, false
	}
	var accID *uuid.UUID
	if req.LinkedAccountID != nil && *req.LinkedAccountID != "" {
		parsed, err := uuid.Parse(*req.LinkedAccountID)
		if err != nil {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid linked_account_id")
			return nil, false
		}
		accID = &parsed
	}
	return &UpsertGoalInput{
		Name:            req.Name,
		Category:        req.Category,
		TargetAmount:    req.TargetAmount,
		CurrentAmount:   req.CurrentAmount,
		LinkedAccountID: accID,
		Currency:        req.Currency,
		TargetDate:      req.TargetDate,
	}, true
}

func (h *Handler) createGoal(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	in, ok := parseGoalReq(c)
	if !ok {
		return
	}
	dto, err := h.svc.CreateGoal(c.Request.Context(), userID, *in)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to create goal")
		return
	}
	httpx.Created(c, dto)
}

func (h *Handler) updateGoal(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid goal id")
		return
	}
	in, ok := parseGoalReq(c)
	if !ok {
		return
	}
	dto, err := h.svc.UpdateGoal(c.Request.Context(), userID, id, *in)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "goal not found")
			return
		}
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to update goal")
		return
	}
	httpx.OK(c, dto)
}

func (h *Handler) deleteGoal(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid goal id")
		return
	}
	if err := h.svc.DeleteGoal(c.Request.Context(), userID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "goal not found")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to delete goal")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) getAnnualReport(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	year := time.Now().Year()
	if raw := c.Query("year"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid year parameter")
			return
		}
		year = parsed
	}
	dto, err := h.svc.GetAnnualReport(c.Request.Context(), userID, year)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to build annual report")
		return
	}
	httpx.OK(c, dto)
}
