package controllers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"fishfarm-backend/config"
	"fishfarm-backend/models"
	"fishfarm-backend/services"
)

// RegisterDevice handles POST /api/devices. The app calls it on start and
// whenever Firebase rotates the phone's token.
func RegisterDevice(c *gin.Context) {
	var req models.DeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Token) < 20 || len(req.Token) > 512 {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "A valid token is required"})
		return
	}

	var dev models.DeviceToken
	err := config.DB.Where("token = ?", req.Token).First(&dev).Error
	switch {
	case err == gorm.ErrRecordNotFound:
		dev = models.DeviceToken{Token: req.Token}
		err = config.DB.Create(&dev).Error
	case err == nil:
		err = config.DB.Model(&dev).Update("updated_at", time.Now().UTC()).Error
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Failed to save device"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Device registered"})
}

// UnregisterDevice handles DELETE /api/devices.
func UnregisterDevice(c *gin.Context) {
	var req models.DeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Token is required"})
		return
	}
	config.DB.Where("token = ?", req.Token).Delete(&models.DeviceToken{})
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Device removed"})
}

// TestPush handles POST /api/devices/test (API key required).
// Query: type=alarm (default) or type=clear, kind=pressure (default) or temperature.
func TestPush(c *gin.Context) {
	kind := c.DefaultQuery("kind", "pressure")
	if kind != "pressure" && kind != "temperature" {
		kind = "pressure"
	}
	data := map[string]string{
		"type":  "alarm",
		"kind":  kind,
		"title": "TEST alarm",
		"body":  "This is a test alarm from the server",
		"count": "1",
	}
	if c.Query("type") == "clear" {
		data = map[string]string{"type": "clear", "kind": kind}
	}
	n, err := services.Broadcast(data, 2*time.Minute)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "devices_notified": n})
}
