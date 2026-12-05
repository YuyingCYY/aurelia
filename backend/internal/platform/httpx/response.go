package httpx

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Standard API error codes aligned with docs/04-api-specification.md.
const (
	CodeInvalidRequest   = "INVALID_REQUEST"
	CodeInvalidDateRange = "INVALID_DATE_RANGE"
	CodeUnauthorized     = "UNAUTHORIZED"
	CodeForbidden        = "FORBIDDEN"
	CodeNotFound         = "NOT_FOUND"
	CodeConflict         = "CONFLICT"
	CodeRateLimited      = "RATE_LIMITED"
	CodeInternalError    = "INTERNAL_ERROR"
	CodeServiceUnavail   = "SERVICE_UNAVAILABLE"
)

// Meta carries pagination metadata for list responses.
type Meta struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
}

// ErrorBody carries structured error details.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details []any  `json:"details"`
}

// Envelope is the unified JSON response wrapper for all REST endpoints.
type Envelope struct {
	Success bool       `json:"success"`
	Data    any        `json:"data,omitempty"`
	Meta    *Meta      `json:"meta,omitempty"`
	Error   *ErrorBody `json:"error,omitempty"`
}

// OK writes a 200 JSON success response.
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Envelope{
		Success: true,
		Data:    data,
	})
}

// Created writes a 201 JSON success response.
func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, Envelope{
		Success: true,
		Data:    data,
	})
}

// OKWithMeta writes a 200 JSON success response with pagination metadata.
func OKWithMeta(c *gin.Context, data any, meta Meta) {
	c.JSON(http.StatusOK, Envelope{
		Success: true,
		Data:    data,
		Meta:    &meta,
	})
}

// Fail writes a standardized error response.
func Fail(c *gin.Context, status int, code, message string, details ...any) {
	if details == nil {
		details = []any{}
	}
	c.JSON(status, Envelope{
		Success: false,
		Error: &ErrorBody{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}
