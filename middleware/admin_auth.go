package middleware

import (
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"

	"fishfarm-backend/config"
)

// AdminKeyAuth protects endpoints that change settings (X-Admin-Key header).
func AdminKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		expected := config.AdminKey()
		if expected == "" {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"success": false,
				"message": "ADMIN_KEY is not configured on the server",
			})
			return
		}
		key := c.GetHeader("X-Admin-Key")
		if subtle.ConstantTimeCompare([]byte(key), []byte(expected)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "Invalid or missing admin key",
			})
			return
		}
		c.Next()
	}
}
