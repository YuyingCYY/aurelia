package trips

import (
	"bytes"
	"errors"
	"fmt"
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
	g := v1.Group("/trips", authMW)
	g.GET("", h.listTrips)
	g.POST("", h.createTrip)
	g.GET("/:id", h.getTrip)
	g.PUT("/:id", h.updateTrip)
	g.DELETE("/:id", h.deleteTrip)
	g.POST("/:id/participants", h.addParticipant)
	g.DELETE("/:id/participants/:pid", h.removeParticipant)
	g.POST("/:id/expenses", h.addExpense)
	g.DELETE("/:id/expenses/:eid", h.deleteExpense)
	g.POST("/:id/settle", h.settleTrip)
	g.POST("/:id/reopen", h.reopenTrip)
	g.PATCH("/:id/settlements/:sid", h.toggleSettlementPaid)
	g.POST("/:id/sync-ledger", h.syncLedger)
	g.GET("/:id/export.csv", h.exportCSV)
}

func (h *Handler) handleErr(c *gin.Context, err error, fallbackMsg string) {
	switch {
	case errors.Is(err, ErrTripNotFound), errors.Is(err, ErrParticipantNotFound), errors.Is(err, ErrExpenseNotFound), errors.Is(err, ErrSettlementNotFound):
		httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, err.Error())
	case errors.Is(err, ErrTripSettled):
		httpx.Fail(c, http.StatusConflict, "TRIP_ALREADY_SETTLED", "此旅程已結算鎖定，如需修改請先點擊「重新開啟編輯」。")
	case errors.Is(err, ErrTripNotSettled):
		httpx.Fail(c, http.StatusConflict, "TRIP_NOT_SETTLED", "請先完成「最終結算」後再同步至個人帳本。")
	case errors.Is(err, ErrTripAlreadySynced):
		httpx.Fail(c, http.StatusConflict, "TRIP_ALREADY_SYNCED", "此旅程的個人花費已入帳至帳本，請勿重複匯入。")
	case errors.Is(err, ErrTripZeroMyShare):
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "您在本趟旅程的應分攤金額為 0，無須入帳。")
	case errors.Is(err, ErrParticipantInUse):
		httpx.Fail(c, http.StatusConflict, "PARTICIPANT_IN_USE", "此旅伴已有關聯的消費紀錄，請先刪除相關花費後再移除。")
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrExactShareMismatch), errors.Is(err, ErrInvalidAmount), errors.Is(err, ErrNoParticipants):
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
	default:
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, fallbackMsg)
	}
}

func (h *Handler) listTrips(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	items, err := h.svc.ListTrips(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err, "failed to list trips")
		return
	}
	httpx.OK(c, items)
}

func (h *Handler) createTrip(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	var req CreateTripInput
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip payload")
		return
	}
	detail, err := h.svc.CreateTrip(c.Request.Context(), userID, req)
	if err != nil {
		h.handleErr(c, err, "failed to create trip")
		return
	}
	httpx.Created(c, detail)
}

func (h *Handler) getTrip(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	detail, err := h.svc.GetTripDetail(c.Request.Context(), userID, tripID)
	if err != nil {
		h.handleErr(c, err, "failed to load trip detail")
		return
	}
	httpx.OK(c, detail)
}

func (h *Handler) updateTrip(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	var req UpdateTripInput
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid update payload")
		return
	}
	detail, err := h.svc.UpdateTrip(c.Request.Context(), userID, tripID, req)
	if err != nil {
		h.handleErr(c, err, "failed to update trip")
		return
	}
	httpx.OK(c, detail)
}

func (h *Handler) deleteTrip(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	if err := h.svc.DeleteTrip(c.Request.Context(), userID, tripID); err != nil {
		h.handleErr(c, err, "failed to delete trip")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) addParticipant(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	var req CreateParticipantInput
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid participant payload")
		return
	}
	p, err := h.svc.AddParticipant(c.Request.Context(), userID, tripID, req)
	if err != nil {
		h.handleErr(c, err, "failed to add participant")
		return
	}
	httpx.Created(c, p)
}

func (h *Handler) removeParticipant(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	pid, err := uuid.Parse(c.Param("pid"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid participant id")
		return
	}
	if err := h.svc.RemoveParticipant(c.Request.Context(), userID, tripID, pid); err != nil {
		h.handleErr(c, err, "failed to remove participant")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *Handler) addExpense(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	var req AddExpenseInput
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid expense payload")
		return
	}
	detail, err := h.svc.AddExpense(c.Request.Context(), userID, tripID, req)
	if err != nil {
		h.handleErr(c, err, "failed to add trip expense")
		return
	}
	httpx.Created(c, detail)
}

func (h *Handler) deleteExpense(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	eid, err := uuid.Parse(c.Param("eid"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid expense id")
		return
	}
	detail, err := h.svc.DeleteExpense(c.Request.Context(), userID, tripID, eid)
	if err != nil {
		h.handleErr(c, err, "failed to delete trip expense")
		return
	}
	httpx.OK(c, detail)
}

func (h *Handler) settleTrip(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	detail, err := h.svc.SettleTrip(c.Request.Context(), userID, tripID)
	if err != nil {
		h.handleErr(c, err, "failed to settle trip")
		return
	}
	httpx.OK(c, detail)
}

func (h *Handler) reopenTrip(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	detail, err := h.svc.ReopenTrip(c.Request.Context(), userID, tripID)
	if err != nil {
		h.handleErr(c, err, "failed to reopen trip")
		return
	}
	httpx.OK(c, detail)
}

type togglePaidReq struct {
	IsPaid bool `json:"is_paid"`
}

func (h *Handler) toggleSettlementPaid(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	sid, err := uuid.Parse(c.Param("sid"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid settlement id")
		return
	}
	var req togglePaidReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid settlement payload")
		return
	}
	res, err := h.svc.ToggleSettlementPaid(c.Request.Context(), userID, tripID, sid, req.IsPaid)
	if err != nil {
		h.handleErr(c, err, "failed to update settlement status")
		return
	}
	httpx.OK(c, res)
}

func (h *Handler) syncLedger(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	var req SyncToLedgerInput
	_ = c.ShouldBindJSON(&req)
	detail, err := h.svc.SyncToLedger(c.Request.Context(), userID, tripID, req)
	if err != nil {
		h.handleErr(c, err, "failed to sync trip share to personal ledger")
		return
	}
	httpx.OK(c, detail)
}

func (h *Handler) exportCSV(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		httpx.Fail(c, http.StatusUnauthorized, httpx.CodeUnauthorized, "unauthorized")
		return
	}
	tripID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid trip id")
		return
	}
	var buf bytes.Buffer
	filename, err := h.svc.ExportTripCSV(c.Request.Context(), userID, tripID, &buf)
	if err != nil {
		h.handleErr(c, err, "failed to export trip csv")
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}
