package portfolio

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
	stocks := v1.Group("/stocks", authMW)
	stocks.GET("/holdings", h.ListHoldings)
	stocks.GET("/holdings/:symbol", h.GetHoldingDetail)
	stocks.POST("/transactions", h.CreateTransaction)
	stocks.DELETE("/transactions/:id", h.DeleteTransaction)

	stocks.GET("/watchlist", h.ListWatchlist)
	stocks.POST("/watchlist", h.AddWatchlist)
	stocks.DELETE("/watchlist/:symbol", h.RemoveWatchlist)
}

func (h *Handler) ListHoldings(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	includeClosed := c.Query("include_closed") == "true"
	items, err := h.svc.ListHoldings(c.Request.Context(), uid, c.Query("market"), includeClosed)
	if err != nil {
		handlePortfolioErr(c, err, "failed to list stock holdings")
		return
	}
	httpx.OK(c, items)
}

func (h *Handler) GetHoldingDetail(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	detail, err := h.svc.GetHoldingDetail(c.Request.Context(), uid, c.Param("symbol"))
	if err != nil {
		handlePortfolioErr(c, err, "failed to get holding detail")
		return
	}
	httpx.OK(c, detail)
}

type createStockTxReq struct {
	Symbol       string `json:"symbol" binding:"required"`
	Market       string `json:"market" binding:"required"`
	SecurityName string `json:"security_name"`
	Sector       string `json:"sector"`
	Action       string `json:"action" binding:"required"`
	Shares       string `json:"shares" binding:"required"`
	Price        string `json:"price" binding:"required"`
	Fee          string `json:"fee"`
	Tax          string `json:"tax"`
	TotalAmount  string `json:"total_amount"`
	Currency     string `json:"currency"`
	TxDate       string `json:"tx_date" binding:"required"`
	Note         string `json:"note"`
}

func (h *Handler) CreateTransaction(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	var req createStockTxReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	dto, err := h.svc.CreateTransaction(c.Request.Context(), uid, CreateStockTxInput{
		Symbol:       req.Symbol,
		Market:       req.Market,
		SecurityName: req.SecurityName,
		Sector:       req.Sector,
		Action:       req.Action,
		Shares:       req.Shares,
		Price:        req.Price,
		Fee:          req.Fee,
		Tax:          req.Tax,
		TotalAmount:  req.TotalAmount,
		Currency:     req.Currency,
		TxDate:       req.TxDate,
		Note:         req.Note,
	})
	if err != nil {
		handlePortfolioErr(c, err, "failed to create stock transaction")
		return
	}
	httpx.Created(c, dto)
}

func (h *Handler) DeleteTransaction(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid transaction id")
		return
	}
	if err := h.svc.DeleteTransaction(c.Request.Context(), uid, id); err != nil {
		handlePortfolioErr(c, err, "failed to delete stock transaction")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) ListWatchlist(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	items, err := h.svc.ListWatchlist(c.Request.Context(), uid)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list watchlist")
		return
	}
	httpx.OK(c, items)
}

type addWatchlistReq struct {
	Symbol   string `json:"symbol" binding:"required"`
	Market   string `json:"market" binding:"required"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
}

func (h *Handler) AddWatchlist(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	var req addWatchlistReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	if err := h.svc.AddWatchlist(c.Request.Context(), uid, req.Symbol, req.Market, req.Name, req.Currency); err != nil {
		handlePortfolioErr(c, err, "failed to add watchlist item")
		return
	}
	httpx.Created(c, gin.H{"added": true})
}

func (h *Handler) RemoveWatchlist(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	if err := h.svc.RemoveWatchlist(c.Request.Context(), uid, c.Param("symbol")); err != nil {
		handlePortfolioErr(c, err, "failed to remove watchlist item")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func handlePortfolioErr(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, ErrInsufficientShares):
		httpx.Fail(c, http.StatusBadRequest, "INSUFFICIENT_SHARES", err.Error())
	case errors.Is(err, ErrInvalidAction), errors.Is(err, ErrInvalidInput):
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, err.Error())
	default:
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, fallback)
	}
}
