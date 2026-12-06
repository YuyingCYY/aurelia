package ledger

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/YuyingCYY/aurelia/backend/internal/middleware"
	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

type MetaHandler struct {
	svc *MetaService
}

func NewMetaHandler(svc *MetaService) *MetaHandler {
	return &MetaHandler{svc: svc}
}

func (h *MetaHandler) RegisterRoutes(v1 *gin.RouterGroup, authMW gin.HandlerFunc) {
	accounts := v1.Group("/accounts", authMW)
	accounts.GET("", h.ListAccounts)
	accounts.POST("", h.CreateAccount)
	accounts.PUT("/:id", h.UpdateAccount)
	accounts.DELETE("/:id", h.DeleteAccount)

	categories := v1.Group("/categories", authMW)
	categories.GET("", h.ListCategories)
	categories.POST("", h.CreateCategory)
	categories.PUT("/:id", h.UpdateCategory)
	categories.DELETE("/:id", h.DeleteCategory)

	tags := v1.Group("/tags", authMW)
	tags.GET("", h.ListTags)
	tags.POST("", h.CreateTag)
	tags.DELETE("/:id", h.DeleteTag)
}

func (h *MetaHandler) ListAccounts(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	includeArchived := c.Query("include_archived") == "true"
	items, err := h.svc.ListAccounts(c.Request.Context(), uid, includeArchived)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list accounts")
		return
	}
	httpx.OK(c, items)
}

type createAccountReq struct {
	Name           string `json:"name" binding:"required,min=1,max=100"`
	Type           string `json:"type" binding:"required"`
	Currency       string `json:"currency"`
	InitialBalance string `json:"initial_balance"`
}

func (h *MetaHandler) CreateAccount(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	var req createAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	acc, err := h.svc.CreateAccount(c.Request.Context(), uid, req.Name, req.Type, req.Currency, req.InitialBalance)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to create account")
		return
	}
	httpx.Created(c, acc)
}

type updateAccountReq struct {
	Name           string `json:"name" binding:"required,min=1,max=100"`
	Type           string `json:"type" binding:"required"`
	Currency       string `json:"currency" binding:"required,len=3"`
	InitialBalance string `json:"initial_balance" binding:"required"`
	IsArchived     bool   `json:"is_archived"`
}

func (h *MetaHandler) UpdateAccount(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid account id")
		return
	}
	var req updateAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	acc, err := h.svc.UpdateAccount(c.Request.Context(), uid, id, req.Name, req.Type, req.Currency, req.InitialBalance, req.IsArchived)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "account not found")
		case errors.Is(err, ErrInvalidInput):
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		default:
			httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to update account")
		}
		return
	}
	httpx.OK(c, acc)
}

func (h *MetaHandler) DeleteAccount(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid account id")
		return
	}
	if err := h.svc.DeleteAccount(c.Request.Context(), uid, id); err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "account not found")
		case errors.Is(err, ErrResourceInUse):
			httpx.Fail(c, http.StatusConflict, httpx.CodeConflict, err.Error())
		default:
			httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to delete account")
		}
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *MetaHandler) ListCategories(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	items, err := h.svc.ListCategories(c.Request.Context(), uid, c.Query("type"))
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list categories")
		return
	}
	httpx.OK(c, items)
}

type createCategoryReq struct {
	Name      string `json:"name" binding:"required,min=1,max=50"`
	Type      string `json:"type" binding:"required"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
	SortOrder int32  `json:"sort_order"`
}

func (h *MetaHandler) CreateCategory(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	var req createCategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	cat, err := h.svc.CreateCategory(c.Request.Context(), uid, req.Name, req.Type, req.Icon, req.Color, req.SortOrder)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to create category")
		return
	}
	httpx.Created(c, cat)
}

type updateCategoryReq struct {
	Name      string `json:"name" binding:"required,min=1,max=50"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
	SortOrder int32  `json:"sort_order"`
}

func (h *MetaHandler) UpdateCategory(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid category id")
		return
	}
	var req updateCategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	cat, err := h.svc.UpdateCategory(c.Request.Context(), uid, id, req.Name, req.Icon, req.Color, req.SortOrder)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "category not found")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to update category")
		return
	}
	httpx.OK(c, cat)
}

func (h *MetaHandler) DeleteCategory(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid category id")
		return
	}
	if err := h.svc.DeleteCategory(c.Request.Context(), uid, id); err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "category not found")
		case errors.Is(err, ErrResourceInUse):
			httpx.Fail(c, http.StatusConflict, httpx.CodeConflict, err.Error())
		default:
			httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to delete category")
		}
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}

func (h *MetaHandler) ListTags(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	items, err := h.svc.ListTags(c.Request.Context(), uid)
	if err != nil {
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to list tags")
		return
	}
	httpx.OK(c, items)
}

type createTagReq struct {
	Name  string `json:"name" binding:"required,min=1,max=50"`
	Color string `json:"color"`
}

func (h *MetaHandler) CreateTag(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	var req createTagReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		return
	}
	tag, err := h.svc.CreateTag(c.Request.Context(), uid, req.Name, req.Color)
	if err != nil {
		switch {
		case errors.Is(err, ErrDuplicateTag):
			httpx.Fail(c, http.StatusConflict, httpx.CodeConflict, err.Error())
		case errors.Is(err, ErrInvalidInput):
			httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, err.Error())
		default:
			httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to create tag")
		}
		return
	}
	httpx.Created(c, tag)
}

func (h *MetaHandler) DeleteTag(c *gin.Context) {
	uid, _ := middleware.UserIDFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid tag id")
		return
	}
	if err := h.svc.DeleteTag(c.Request.Context(), uid, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Fail(c, http.StatusNotFound, httpx.CodeNotFound, "tag not found")
			return
		}
		httpx.Fail(c, http.StatusInternalServerError, httpx.CodeInternalError, "failed to delete tag")
		return
	}
	httpx.OK(c, gin.H{"deleted": true})
}
