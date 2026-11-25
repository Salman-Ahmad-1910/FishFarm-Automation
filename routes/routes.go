package routes

import (
	"github.com/gin-gonic/gin"

	"fishfarm-backend/controllers"
	"fishfarm-backend/middleware"
)

// RegisterRoutes sets up all API routes.
func RegisterRoutes(r *gin.Engine) {
	api := r.Group("/api")
	{
		pressure := api.Group("/pressure")
		{
			pressure.POST("", middleware.APIKeyAuth(), controllers.ReceivePressure)
			pressure.GET("/current", controllers.GetCurrentPressure)
			pressure.GET("/alarms", controllers.GetActiveAlarms)
		}

		temperature := api.Group("/temperature")
		{
			temperature.POST("", middleware.APIKeyAuth(), controllers.ReceiveTemperature)
			temperature.GET("/current", controllers.GetCurrentTemperature)
			temperature.GET("/alarms", controllers.GetTemperatureAlarms)
		}

		// History: 6-hour averages and online/offline time per sensor.
		history := api.Group("/history")
		{
			history.GET("/readings", controllers.GetHistoryReadings)
			history.GET("/status", controllers.GetHistoryStatus)
		}

		// Phones register their Firebase token here to receive alarm pushes.
		devices := api.Group("/devices")
		{
			devices.POST("", controllers.RegisterDevice)
			devices.DELETE("", controllers.UnregisterDevice)
			devices.POST("/test", middleware.APIKeyAuth(), controllers.TestPush)
		}

		// Limits are set from the mobile app by the farm user, so no server-side
		// secret (ADMIN_KEY) is required to read or change them.
		limits := api.Group("/limits")
		{
			limits.GET("", controllers.GetLimits)
			limits.PUT("/:sensor_id", controllers.UpdateLimit)
			limits.DELETE("/:sensor_id", controllers.ResetLimit)
		}
	}
}
