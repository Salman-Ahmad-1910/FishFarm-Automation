package models

import (
	"time"

	"fishfarm-backend/config"
)

// PressureReading stores only the latest reading for each pressure sensor.
type PressureReading struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	SensorID    string     `gorm:"uniqueIndex;not null;size:64" json:"sensor_id"`
	PressureKPa *float64   `gorm:"column:pressure_kpa" json:"pressure_kpa"`
	Unit        string     `gorm:"size:8;not null;default:kPa" json:"unit"`
	AlarmStatus string     `gorm:"size:32;not null;default:SENSOR_OFFLINE" json:"alarm_status"`
	LastSeen    *time.Time `gorm:"column:last_seen" json:"last_seen"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// TableName overrides the default table name.
func (PressureReading) TableName() string {
	return "pressure_readings"
}

// PressureRequest is the JSON body sent by the ESP32.
type PressureRequest struct {
	SensorID    string   `json:"sensor_id" binding:"required"`
	PressureKPa *float64 `json:"pressure_kpa" binding:"required"`
}

// CurrentPressureResponse is returned by GET /api/pressure/current.
type CurrentPressureResponse struct {
	SensorID    string     `json:"sensor_id"`
	PressureKPa *float64   `json:"pressure_kpa"`
	Unit        string     `json:"unit"`
	AlarmStatus string     `json:"alarm_status"`
	IsOnline    bool       `json:"is_online"`
	LastSeen    *time.Time `json:"last_seen"`
}

// AlarmResponseItem is returned by GET /api/pressure/alarms.
type AlarmResponseItem struct {
	SensorID    string     `json:"sensor_id"`
	PressureKPa *float64   `json:"pressure_kpa"`
	Unit        string     `json:"unit"`
	AlarmStatus string     `json:"alarm_status"`
	IsOnline    bool       `json:"is_online"`
	LastSeen    *time.Time `json:"last_seen"`
}

// PostResponseData is returned on a successful POST.
type PostResponseData struct {
	SensorID    string     `json:"sensor_id"`
	PressureKPa float64    `json:"pressure_kpa"`
	Unit        string     `json:"unit"`
	AlarmStatus string     `json:"alarm_status"`
	LastSeen    *time.Time `json:"last_seen"`
}

// IsOnline reports whether a sensor is online based on last_seen.
func IsOnline(lastSeen *time.Time) bool {
	if lastSeen == nil {
		return false
	}
	return time.Since(*lastSeen).Seconds() <= float64(config.Cfg.SensorOfflineAfterSeconds)
}

// CalculateAlarmStatus determines the alarm state for a sensor.
func CalculateAlarmStatus(sensorID string, pressure *float64, lastSeen *time.Time) string {
	// Offline check first for sensors that have never reported or timed out.
	if !IsOnline(lastSeen) {
		// If the sensor has never reported, it is offline regardless of thresholds.
		if lastSeen == nil {
			return "SENSOR_OFFLINE"
		}
		// Timed out -> offline.
		return "SENSOR_OFFLINE"
	}

	min, max := config.GetThresholds(sensorID)
	if min == nil || max == nil {
		return "NOT_CONFIGURED"
	}

	if pressure == nil {
		return "SENSOR_OFFLINE"
	}
	if *pressure < *min {
		return "LOW_PRESSURE"
	}
	if *pressure > *max {
		return "HIGH_PRESSURE"
	}
	return "NORMAL"
}
