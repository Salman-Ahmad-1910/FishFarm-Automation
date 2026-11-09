package main

import (
	"log"

	"github.com/gin-gonic/gin"

	"fishfarm-backend/config"
	"fishfarm-backend/controllers"
	"fishfarm-backend/models"
	"fishfarm-backend/routes"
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

	// Create the pressure_readings table if it does not exist.
	if err := config.DB.AutoMigrate(&models.PressureReading{}); err != nil {
		log.Fatalf("migration error: %v", err)
	}

	// Ensure exactly two sensor records exist.
	if err := controllers.EnsureSensorRecords(); err != nil {
		log.Fatalf("sensor init error: %v", err)
	}

	r := gin.Default()
	routes.RegisterRoutes(r)

	addr := ":" + config.Cfg.AppPort
	log.Printf("Server starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
