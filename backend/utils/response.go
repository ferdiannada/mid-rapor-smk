package utils

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Response adalah format standar payload JSON aplikasi
type Response struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// Success mengirimkan HTTP response sukses berformat konsisten
func Success(c *gin.Context, code int, message string, extra ...gin.H) {
	res := gin.H{
		"status":  "success",
		"message": message,
	}
	for _, h := range extra {
		for k, v := range h {
			res[k] = v
		}
	}
	c.JSON(code, res)
}

// Error mengirimkan HTTP response error dengan status "error", pesan, dan menghentikan middleware chain
func Error(c *gin.Context, code int, message string) {
	c.AbortWithStatusJSON(code, gin.H{
		"status":  "error",
		"message": message,
	})
}

// BadRequest adalah helper untuk HTTP 400 Bad Request
func BadRequest(c *gin.Context, message string) {
	Error(c, http.StatusBadRequest, message)
}

// Unauthorized adalah helper untuk HTTP 401 Unauthorized
func Unauthorized(c *gin.Context, message string) {
	Error(c, http.StatusUnauthorized, message)
}

// Forbidden adalah helper untuk HTTP 403 Forbidden
func Forbidden(c *gin.Context, message string) {
	Error(c, http.StatusForbidden, message)
}

// NotFound adalah helper untuk HTTP 404 Not Found
func NotFound(c *gin.Context, message string) {
	Error(c, http.StatusNotFound, message)
}

// InternalError adalah helper untuk HTTP 500 Internal Server Error
func InternalError(c *gin.Context, message string) {
	Error(c, http.StatusInternalServerError, message)
}
