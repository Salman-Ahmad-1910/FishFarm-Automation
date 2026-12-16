package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Config holds all application configuration loaded from environment variables.
type Config struct {
	AppPort string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	APIKey string

	// Per-sensor safe pressure thresholds. Nil means not configured.
	Sensor1Min *float64
	Sensor1Max *float64
	Sensor2Min *float64
	Sensor2Max *float64

	SensorOfflineAfterSeconds int
}

// Cfg is the global configuration instance.
var Cfg Config

// DB is the global GORM database handle.
var DB *gorm.DB

// SensorIDs recognized by the system.
const (
	Sensor1ID = "pressure_sensor_01"
	Sensor2ID = "pressure_sensor_02"
)

// LoadConfig reads the .env file and validates required settings.
func LoadConfig() error {
	// Load .env if present. Missing file is not fatal (env may be set externally).
	_ = godotenv.Load()

	Cfg.AppPort = getEnv("APP_PORT", "8080")

	Cfg.DBHost = os.Getenv("DB_HOST")
	Cfg.DBPort = getEnv("DB_PORT", "5432")
	Cfg.DBUser = os.Getenv("DB_USER")
	Cfg.DBPassword = os.Getenv("DB_PASSWORD")
	Cfg.DBName = os.Getenv("DB_NAME")
	Cfg.DBSSLMode = getEnv("DB_SSLMODE", "require")

	Cfg.APIKey = os.Getenv("API_KEY")

	Cfg.Sensor1Min = parseOptionalFloat("SENSOR_1_MIN_KPA")
	Cfg.Sensor1Max = parseOptionalFloat("SENSOR_1_MAX_KPA")
	Cfg.Sensor2Min = parseOptionalFloat("SENSOR_2_MIN_KPA")
	Cfg.Sensor2Max = parseOptionalFloat("SENSOR_2_MAX_KPA")

	// Mark a sensor offline quickly when its ESP32 stops sending data.
	offlineStr := getEnv("SENSOR_OFFLINE_AFTER_SECONDS", "60")
	offline, err := strconv.Atoi(offlineStr)
	if err != nil || offline <= 0 {
		return fmt.Errorf("SENSOR_OFFLINE_AFTER_SECONDS must be a positive integer")
	}
	Cfg.SensorOfflineAfterSeconds = offline

	// Validate required settings.
	if Cfg.DBHost == "" {
		return fmt.Errorf("DB_HOST is required")
	}
	if Cfg.DBUser == "" {
		return fmt.Errorf("DB_USER is required")
	}
	if Cfg.DBName == "" {
		return fmt.Errorf("DB_NAME is required")
	}
	if Cfg.APIKey == "" {
		return fmt.Errorf("API_KEY is required")
	}

	return nil
}

// ConnectDatabase opens the PostgreSQL connection and runs migrations.
func ConnectDatabase() error {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
		Cfg.DBHost, Cfg.DBPort, Cfg.DBUser, Cfg.DBPassword, Cfg.DBName, Cfg.DBSSLMode,
	)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("failed to get sql db: %w", err)
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(time.Hour)

	DB = db
	return nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func parseOptionalFloat(key string) *float64 {
	v := os.Getenv(key)
	if v == "" {
		return nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return nil
	}
	return &f
}

// GetThresholds returns the configured min/max for a sensor (may be nil).
func GetThresholds(sensorID string) (min, max *float64) {
	switch sensorID {
	case Sensor1ID:
		return Cfg.Sensor1Min, Cfg.Sensor1Max
	case Sensor2ID:
		return Cfg.Sensor2Min, Cfg.Sensor2Max
	}
	return nil, nil
}

// IsValidSensorID reports whether the sensor ID is recognized.
func IsValidSensorID(id string) bool {
	return id == Sensor1ID || id == Sensor2ID
}

// TimeNowUTC returns current UTC time.
func TimeNowUTC() time.Time {
	return time.Now().UTC()
}
