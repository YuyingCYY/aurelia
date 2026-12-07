package transfer

import (
	"errors"
	"fmt"
	"net/http"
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
	exp := v1.Group("/export", authMW)
	exp.GET("/transactions.csv", h.exportTransactionsCSV)
	exp.GET("/stocks.csv", h.exportStocksCSV)

	imp := v1.Group("/import", authMW)
	imp.POST("/transactions/preview", h.previewTransactionsCSV)
	imp.POST("/transactions/commit", h.commitTransactionsCSV)
}

func (h *Handler) exportTransactionsCSV(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}

	filename := fmt.Sprintf("aurelia-transactions-%s.csv", time.Now().Format("20060102"))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Status(http.StatusOK)

	if err := h.svc.StreamExportTransactionsCSV(
		c.Request.Context(),
		userID,
		c.Query("start_date"),
		c.Query("end_date"),
		c.Writer,
	); err != nil {
		// Response headers already sent when streaming started
		return
	}
}

func (h *Handler) exportStocksCSV(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}

	filename := fmt.Sprintf("aurelia-stocks-%s.csv", time.Now().Format("20060102"))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Status(http.StatusOK)

	_ = h.svc.StreamExportStocksCSV(c.Request.Context(), userID, c.Writer)
}

type csvImportRequest struct {
	CSVContent string         `json:"csv_content" binding:"required"`
	AccountID  *string        `json:"account_id"`
	Mapping    *ColumnMapping `json:"mapping"`
}

func (h *Handler) previewTransactionsCSV(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}

	var req csvImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "csv_content is required")
		return
	}
	if len(req.CSVContent) > MaxImportCSVBytes {
		httpx.Fail(c, http.StatusRequestEntityTooLarge, httpx.CodeInvalidRequest, "CSV 檔案大小上限為 2MB")
		return
	}

	res, err := h.svc.PreviewTransactionsCSV(c.Request.Context(), userID, req.CSVContent, req.Mapping)
	if err != nil {
		if errors.Is(err, ErrInvalidCSV) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to preview CSV")
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) commitTransactionsCSV(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}

	var req csvImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "csv_content is required")
		return
	}
	if len(req.CSVContent) > MaxImportCSVBytes {
		httpx.Fail(c, http.StatusRequestEntityTooLarge, httpx.CodeInvalidRequest, "CSV 檔案大小上限為 2MB")
		return
	}

	var accID *uuid.UUID
	if req.AccountID != nil && *req.AccountID != "" {
		parsed, err := uuid.Parse(*req.AccountID)
		if err != nil {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid account_id")
			return
		}
		accID = &parsed
	}

	res, err := h.svc.CommitTransactionsCSV(c.Request.Context(), userID, accID, req.CSVContent, req.Mapping)
	if err != nil {
		if errors.Is(err, ErrInvalidCSV) || errors.Is(err, ErrImportValidationFailed) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to commit CSV import")
		return
	}
	httpx.OK(c, res)
}
