package models

import "time"

// HistoryBucket holds the running totals of every reading a sensor sent during
// one 6-hour window. The average is value_sum / samples, so the database keeps
// 4 rows per sensor per day instead of every single reading.
type HistoryBucket struct {
	ID          uint      `gorm:"primaryKey"`
	Kind        string    `gorm:"size:16;not null;uniqueIndex:idx_history_bucket"`
	SensorID    string    `gorm:"size:64;not null;uniqueIndex:idx_history_bucket"`
	BucketStart time.Time `gorm:"not null;uniqueIndex:idx_history_bucket"`
	ValueSum    float64   `gorm:"not null"`
	Samples     int       `gorm:"not null"`
	MinValue    float64   `gorm:"not null"`
	MaxValue    float64   `gorm:"not null"`
	UpdatedAt   time.Time
}

// TableName overrides the default table name.
func (HistoryBucket) TableName() string {
	return "history_buckets"
}

// StatusPeriod is one stretch of time a sensor was online or offline.
// EndedAt is nil while the period is still running.
type StatusPeriod struct {
	ID        uint       `gorm:"primaryKey"`
	Kind      string     `gorm:"size:16;not null"`
	SensorID  string     `gorm:"size:64;not null;index:idx_status_sensor"`
	Online    bool       `gorm:"not null"`
	StartedAt time.Time  `gorm:"not null"`
	EndedAt   *time.Time `gorm:"index:idx_status_sensor"`
}

// TableName overrides the default table name.
func (StatusPeriod) TableName() string {
	return "sensor_status_periods"
}
