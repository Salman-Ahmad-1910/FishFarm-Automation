package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"fishfarm-backend/config"
)

// APIKeyAuth validates the X-API-Key header for protected endpoints.
func APIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.GetHeader("X-API-Key")
		if key == "" || key != config.Cfg.APIKey {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"success": false,
				"message": "Invalid or missing API key",
			})
			return
		}
		c.Next()
	}
}
