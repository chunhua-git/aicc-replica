// Package httputil defines the unified response envelope and pagination helpers.
package httputil

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// Envelope is the unified response shape: {success, data, message, error_code}.
type Envelope struct {
	Success   bool        `json:"success"`
	Data      interface{} `json:"data,omitempty"`
	Message   string      `json:"message,omitempty"`
	ErrorCode string      `json:"error_code,omitempty"`
}

// Page is the paginated list shape: {items, total, page, page_size}.
type Page struct {
	Items    interface{} `json:"items"`
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}

func OK(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Envelope{Success: true, Data: data})
}

func Created(c *gin.Context, data interface{}) {
	c.JSON(http.StatusCreated, Envelope{Success: true, Data: data})
}

func Fail(c *gin.Context, status int, code, msg string) {
	c.JSON(status, Envelope{Success: false, Message: msg, ErrorCode: code})
}

// Pagination parses ?page=&page_size= (defaults 1/20, page_size capped at 200).
func Pagination(c *gin.Context) (page, pageSize int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func Offset(page, pageSize int) int { return (page - 1) * pageSize }
