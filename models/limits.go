package models

import (
	"sync"
	"time"

	"gorm.io/gorm/clause"

	"fishfarm-backend/config"
)

// SensorLimit stores the user-defined alarm limits for one sensor.
type SensorLimit struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	SensorID  string    `gorm:"uniqueIndex;not null;size:64" json:"sensor_id"`
	MinValue  float64   `gorm:"column:min_value;not null" json:"min"`
	MaxValue  float64   `gorm:"column:max_value;not null" json:"max"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName overrides the default table name.
func (SensorLimit) TableName() string {
	return "sensor_limits"
}

var (
	limitMu    sync.RWMutex
	limitCache = map[string]SensorLimit{}
)

// LoadLimits loads all saved limits from the database into memory.
func LoadLimits() error {
	var rows []SensorLimit
	if err := config.DB.Find(&rows).Error; err != nil {
		return err
	}
	m := make(map[string]SensorLimit, len(rows))
	for _, r := range rows {
		m[r.SensorID] = r
	}
	limitMu.Lock()
	limitCache = m
	limitMu.Unlock()
	return nil
}

// SaveLimit stores (or updates) the limits for a sensor.
func SaveLimit(sensorID string, min, max float64) error {
	rec := SensorLimit{SensorID: sensorID, MinValue: min, MaxValue: max}
	err := config.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "sensor_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"min_value", "max_value", "updated_at"}),
	}).Create(&rec).Error
	if err != nil {
		return err
	}
	limitMu.Lock()
	limitCache[sensorID] = rec
	limitMu.Unlock()
	return nil
}

// DeleteLimit removes the saved limits so the sensor falls back to the .env defaults.
func DeleteLimit(sensorID string) error {
	if err := config.DB.Where("sensor_id = ?", sensorID).Delete(&SensorLimit{}).Error; err != nil {
		return err
	}
	limitMu.Lock()
	delete(limitCache, sensorID)
	limitMu.Unlock()
	return nil
}

// EffectiveLimits returns the limits used for alarms. Saved (custom) limits win;
// otherwise the .env defaults are used. source is "custom", "default" or "none".
func EffectiveLimits(sensorID string) (min, max *float64, source string) {
	limitMu.RLock()
	l, ok := limitCache[sensorID]
	limitMu.RUnlock()
	if ok {
		lo, hi := l.MinValue, l.MaxValue
		return &lo, &hi, "custom"
	}

	var mn, mx *float64
	if config.IsValidTemperatureSensorID(sensorID) {
		mn, mx = config.GetTemperatureThresholds()
	} else {
		mn, mx = config.GetThresholds(sensorID)
	}
	if mn != nil && mx != nil {
		return mn, mx, "default"
	}
	return nil, nil, "none"
}
