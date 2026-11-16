package models

import (
	"time"

	"fishfarm-backend/config"
)

// TemperatureReading stores only the latest reading for each temperature sensor.
type TemperatureReading struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	SensorID     string     `gorm:"uniqueIndex;not null;size:64" json:"sensor_id"`
	TemperatureC *float64   `gorm:"column:temperature_c" json:"temperature_c"`
	Unit         string     `gorm:"size:8;not null;default:C" json:"unit"`
	AlarmStatus  string     `gorm:"size:32;not null;default:SENSOR_OFFLINE" json:"alarm_status"`
	LastSeen     *time.Time `gorm:"column:last_seen" json:"last_seen"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// TableName overrides the default table name.
func (TemperatureReading) TableName() string {
	return "temperature_readings"
}

// TemperatureRequest is the JSON body sent by the ESP32.
type TemperatureRequest struct {
	SensorID     string   `json:"sensor_id" binding:"required"`
	TemperatureC *float64 `json:"temperature_c" binding:"required"`
}

// CurrentTemperatureResponse is returned by GET /api/temperature/current
// and, for active alarms only, by GET /api/temperature/alarms.
type CurrentTemperatureResponse struct {
	SensorID     string     `json:"sensor_id"`
	TemperatureC *float64   `json:"temperature_c"`
	Unit         string     `json:"unit"`
	AlarmStatus  string     `json:"alarm_status"`
	IsOnline     bool       `json:"is_online"`
	LastSeen     *time.Time `json:"last_seen"`
}

// TemperaturePostData is returned on a successful POST.
type TemperaturePostData struct {
	SensorID     string     `json:"sensor_id"`
	TemperatureC float64    `json:"temperature_c"`
	Unit         string     `json:"unit"`
	AlarmStatus  string     `json:"alarm_status"`
	LastSeen     *time.Time `json:"last_seen"`
}

// CalculateTemperatureAlarmStatus determines the alarm state for a temperature sensor.
func CalculateTemperatureAlarmStatus(temp *float64, lastSeen *time.Time) string {
	if !IsOnline(lastSeen) || temp == nil {
		return "SENSOR_OFFLINE"
	}

	min, max := config.GetTemperatureThresholds()
	if min == nil || max == nil {
		return "NOT_CONFIGURED"
	}

	if *temp < *min {
		return "LOW_TEMPERATURE"
	}
	if *temp > *max {
		return "HIGH_TEMPERATURE"
	}
	return "NORMAL"
}
