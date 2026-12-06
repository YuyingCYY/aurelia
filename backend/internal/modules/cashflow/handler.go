package cashflow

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
	rec := v1.Group("/recurring", authMW)
	rec.GET("", h.ListRecurring)
	rec.POST("", h.CreateRecurring)
	rec.PUT("/:id", h.UpdateRecurring)
	rec.DELETE("/:id", h.DeleteRecurring)

	inc := v1.Group("/incomes", authMW)
	inc.GET("/profiles", h.ListIncomeProfiles)
	inc.POST("/profiles", h.CreateIncomeProfile)
	inc.DELETE("/profiles/:id", h.DeleteIncomeProfile)
	inc.GET("/monthly", h.ListMonthlyIncomes)
	inc.PUT("/monthly/:year_month", h.OverrideMonthlyIncome)
}

type recurringReq struct {
	AccountID          *uuid.UUID `json:"account_id"`
	CategoryID         *uuid.UUID `json:"category_id"`
	Name               string     `json:"name" binding:"required"`
	Amount             string     `json:"amount" binding:"required"`
	Currency           string     `json:"currency"`
	Frequency          string     `json:"frequency"`
	BillingDay         int16      `json:"billing_day" binding:"required,min=1,max=31"`
	StartDate          string     `json:"start_date" binding:"required"`
	EndDate            string     `json:"end_date"`
	IsLoan             bool       `json:"is_loan"`
	TotalInstallments  *int32     `json:"total_installments"`
	PaidInstallments   int32      `json:"paid_installments"`
	PrincipalRemaining string     `json:"principal_remaining"`
	InterestRate       string     `json:"interest_rate"`
	IsActive           *bool      `json:"is_active"`
}

func (h *Handler) ListRecurring(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	items, err := h.svc.ListRecurring(c.Request.Context(), uid)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list recurring rules")
		return
	}
	httpx.OK(c, items)
}

func (h *Handler) CreateRecurring(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	var req recurringReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	dto, err := h.svc.CreateRecurring(c.Request.Context(), uid, UpsertRecurringInput{
		AccountID:          req.AccountID,
		CategoryID:         req.CategoryID,
		Name:               req.Name,
		Amount:             req.Amount,
		Currency:           req.Currency,
		Frequency:          req.Frequency,
		BillingDay:         req.BillingDay,
		StartDate:          req.StartDate,
		EndDate:            req.EndDate,
		IsLoan:             req.IsLoan,
		TotalInstallments:  req.TotalInstallments,
		PaidInstallments:   req.PaidInstallments,
		PrincipalRemaining: req.PrincipalRemaining,
		InterestRate:       req.InterestRate,
		IsActive:           active,
	})
	if err != nil {
		handleCashflowErr(c, err, "failed to create recurring rule")
		return
	}
	httpx.Created(c, dto)
}

func (h *Handler) UpdateRecurring(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid recurring rule id")
		return
	}
	var req recurringReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	dto, err := h.svc.UpdateRecurring(c.Request.Context(), uid, id, UpsertRecurringInput{
		AccountID:          req.AccountID,
		CategoryID:         req.CategoryID,
		Name:               req.Name,
		Amount:             req.Amount,
		Currency:           req.Currency,
		Frequency:          req.Frequency,
		BillingDay:         req.BillingDay,
		StartDate:          req.StartDate,
		EndDate:            req.EndDate,
		IsLoan:             req.IsLoan,
		TotalInstallments:  req.TotalInstallments,
		PaidInstallments:   req.PaidInstallments,
		PrincipalRemaining: req.PrincipalRemaining,
		InterestRate:       req.InterestRate,
		IsActive:           active,
	})
	if err != nil {
		handleCashflowErr(c, err, "failed to update recurring rule")
		return
	}
	httpx.OK(c, dto)
}

func (h *Handler) DeleteRecurring(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid recurring rule id")
		return
	}
	if err := h.svc.DeleteRecurring(c.Request.Context(), uid, id); err != nil {
		handleCashflowErr(c, err, "failed to delete recurring rule")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

type incomeProfileReq struct {
	Name         string `json:"name" binding:"required"`
	PayType      string `json:"pay_type" binding:"required"`
	BaseAmount   string `json:"base_amount" binding:"required"`
	AnnualMonths string `json:"annual_months"`
	PayDay       int16  `json:"pay_day"`
	Currency     string `json:"currency"`
	IsActive     *bool  `json:"is_active"`
}

func (h *Handler) ListIncomeProfiles(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	items, err := h.svc.ListIncomeProfiles(c.Request.Context(), uid)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list income profiles")
		return
	}
	httpx.OK(c, items)
}

func (h *Handler) CreateIncomeProfile(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	var req incomeProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	dto, err := h.svc.CreateIncomeProfile(c.Request.Context(), uid, UpsertIncomeProfileInput{
		Name:         req.Name,
		PayType:      req.PayType,
		BaseAmount:   req.BaseAmount,
		AnnualMonths: req.AnnualMonths,
		PayDay:       req.PayDay,
		Currency:     req.Currency,
		IsActive:     active,
	})
	if err != nil {
		handleCashflowErr(c, err, "failed to create income profile")
		return
	}
	httpx.Created(c, dto)
}

func (h *Handler) DeleteIncomeProfile(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid income profile id")
		return
	}
	if err := h.svc.DeleteIncomeProfile(c.Request.Context(), uid, id); err != nil {
		handleCashflowErr(c, err, "failed to delete income profile")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) ListMonthlyIncomes(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	items, err := h.svc.ListMonthlyIncomes(c.Request.Context(), uid, c.Query("year_month"))
	if err != nil {
		handleCashflowErr(c, err, "failed to list monthly incomes")
		return
	}
	httpx.OK(c, items)
}

type overrideMonthlyReq struct {
	IncomeProfileID uuid.UUID          `json:"income_profile_id" binding:"required"`
	Adjustments     []IncomeAdjustment `json:"adjustments"`
	ActualAmount    string             `json:"actual_amount"`
	Note            string             `json:"note"`
}

func (h *Handler) OverrideMonthlyIncome(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	yearMonth := c.Param("year_month")
	var req overrideMonthlyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	dto, err := h.svc.OverrideMonthlyIncome(c.Request.Context(), uid, yearMonth, OverrideMonthlyIncomeInput{
		IncomeProfileID: req.IncomeProfileID,
		Adjustments:     req.Adjustments,
		ActualAmount:    req.ActualAmount,
		Note:            req.Note,
	})
	if err != nil {
		handleCashflowErr(c, err, "failed to override monthly income")
		return
	}
	httpx.OK(c, dto)
}

func handleCashflowErr(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, err.Error())
	default:
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, fallback)
	}
}
