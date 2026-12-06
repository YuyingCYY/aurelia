package ledger

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

type TxHandler struct {
	svc *TxService
}

func NewTxHandler(svc *TxService) *TxHandler {
	return &TxHandler{svc: svc}
}

func (h *TxHandler) RegisterRoutes(v1 *gin.RouterGroup, authMW gin.HandlerFunc) {
	txs := v1.Group("/transactions", authMW)
	txs.GET("", h.List)
	txs.POST("", h.Create)
	txs.PUT("/:id", h.Update)
	txs.DELETE("/:id", h.Delete)
}

type upsertTxReq struct {
	AccountID    *uuid.UUID  `json:"account_id"`
	ToAccountID  *uuid.UUID  `json:"to_account_id"`
	CategoryID   *uuid.UUID  `json:"category_id"`
	Type         string      `json:"type" binding:"required"`
	Amount       string      `json:"amount" binding:"required"`
	Currency     string      `json:"currency"`
	ExchangeRate string      `json:"exchange_rate"`
	TxDate       string      `json:"tx_date" binding:"required"`
	Note         string      `json:"note"`
	TagIDs       []uuid.UUID `json:"tag_ids"`
}

func (h *TxHandler) List(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)

	parseOptionalUUID := func(param string) (*uuid.UUID, bool) {
		raw := c.Query(param)
		if raw == "" {
			return nil, true
		}
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return nil, false
		}
		return &parsed, true
	}

	accID, ok := parseOptionalUUID("account_id")
	if !ok {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid account_id")
		return
	}
	catID, ok := parseOptionalUUID("category_id")
	if !ok {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid category_id")
		return
	}
	tagID, ok := parseOptionalUUID("tag_id")
	if !ok {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid tag_id")
		return
	}

	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))

	res, err := h.svc.List(c.Request.Context(), uid, TransactionFilter{
		YearMonth:  c.Query("year_month"),
		StartDate:  c.Query("start_date"),
		EndDate:    c.Query("end_date"),
		Type:       c.Query("type"),
		AccountID:  accID,
		CategoryID: catID,
		TagID:      tagID,
		Keyword:    c.Query("q"),
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		handleTxError(c, err, "failed to list transactions")
		return
	}

	httpx.OKWithMeta(c, res, httpx.Meta{
		Page:     res.Page,
		PageSize: res.Size,
		Total:    res.Total,
	})
}

func (h *TxHandler) Create(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	var req upsertTxReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}

	dto, err := h.svc.Create(c.Request.Context(), uid, UpsertTransactionInput{
		AccountID:    req.AccountID,
		ToAccountID:  req.ToAccountID,
		CategoryID:   req.CategoryID,
		Type:         req.Type,
		Amount:       req.Amount,
		Currency:     req.Currency,
		ExchangeRate: req.ExchangeRate,
		TxDate:       req.TxDate,
		Note:         req.Note,
		TagIDs:       req.TagIDs,
	})
	if err != nil {
		handleTxError(c, err, "failed to create transaction")
		return
	}
	httpx.Created(c, dto)
}

func (h *TxHandler) Update(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	txID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid transaction id")
		return
	}

	var req upsertTxReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}

	dto, err := h.svc.Update(c.Request.Context(), uid, txID, UpsertTransactionInput{
		AccountID:    req.AccountID,
		ToAccountID:  req.ToAccountID,
		CategoryID:   req.CategoryID,
		Type:         req.Type,
		Amount:       req.Amount,
		Currency:     req.Currency,
		ExchangeRate: req.ExchangeRate,
		TxDate:       req.TxDate,
		Note:         req.Note,
		TagIDs:       req.TagIDs,
	})
	if err != nil {
		handleTxError(c, err, "failed to update transaction")
		return
	}
	httpx.OK(c, dto)
}

func (h *TxHandler) Delete(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	txID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid transaction id")
		return
	}

	if err := h.svc.Delete(c.Request.Context(), uid, txID); err != nil {
		handleTxError(c, err, "failed to delete transaction")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func handleTxError(c *gin.Context, err error, fallbackMsg string) {
	switch {
	case errors.Is(err, ErrInvalidDateRange):
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidDateRange, err.Error())
	case errors.Is(err, ErrSameAccountTransfer), errors.Is(err, ErrInvalidInput):
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, err.Error())
	default:
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, fallbackMsg)
	}
}
