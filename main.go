package main

import (
	"log"

	"github.com/gin-gonic/gin"

	"fishfarm-backend/config"
	"fishfarm-backend/controllers"
	"fishfarm-backend/models"
	"fishfarm-backend/routes"
	"fishfarm-backend/services"
)

func main() {
	// Load configuration from .env / environment.
	if err := config.LoadConfig(); err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	// Connect to PostgreSQL.
	if err := config.ConnectDatabase(); err != nil {
		log.Fatalf("database connection error: %v", err)
	}

	// Create the pressure_readings and temperature_readings tables if they do not exist.
	if err := config.DB.AutoMigrate(&models.PressureReading{}, &models.TemperatureReading{}, &models.SensorLimit{}, &models.DeviceToken{}, &models.HistoryBucket{}, &models.StatusPeriod{}); err != nil {
		log.Fatalf("migration error: %v", err)
	}

	// Load user-defined alarm limits into memory.
	if err := models.LoadLimits(); err != nil {
		log.Fatalf("limits load error: %v", err)
	}

	// Ensure exactly two sensor records exist.
	if err := controllers.EnsureSensorRecords(); err != nil {
		log.Fatalf("sensor init error: %v", err)
	}

	// Ensure one record exists for each temperature sensor.
	if err := controllers.EnsureTemperatureSensorRecords(); err != nil {
		log.Fatalf("temperature sensor init error: %v", err)
	}

	// Push alarms to registered phones even when the app is closed.
	services.StartAlarmWatcher()

	// Keep 6-hour averages and the online/offline log for 15 days.
	services.StartHistoryJobs()

	r := gin.Default()
	routes.RegisterRoutes(r)

	addr := ":" + config.Cfg.AppPort
	log.Printf("Server starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
