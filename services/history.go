package services

import (
	"log"
	"time"

	"fishfarm-backend/config"
	"fishfarm-backend/models"
)

const bucketWindow = 6 * time.Hour

// historyOffset is the local time zone used to cut days and 6-hour windows
// (00-06, 06-12, 12-18, 18-24). Default +05:00 (Pakistan).
func historyOffset() time.Duration {
	return time.Duration(envInt("HISTORY_UTC_OFFSET_MINUTES", 300)) * time.Minute
}

// HistoryDays is how many days of history are kept (default 15).
func HistoryDays() int {
	return envInt("HISTORY_DAYS", 15)
}

// BucketStart returns the start (UTC) of the 6-hour window that contains t.
func BucketStart(t time.Time) time.Time {
	off := historyOffset()
	local := t.UTC().Add(off)
	return local.Truncate(bucketWindow).Add(-off)
}

// HistoryCutoff is the oldest moment (UTC) that is still kept: the start of
// the local day that is HistoryDays-1 days before today.
func HistoryCutoff(now time.Time) time.Time {
	off := historyOffset()
	local := now.UTC().Add(off)
	midnight := local.Truncate(24 * time.Hour).Add(-off)
	return midnight.Add(-time.Duration(HistoryDays()-1) * 24 * time.Hour)
}

// RecordSample adds one reading to its 6-hour bucket. Errors are only logged:
// history must never make a sensor upload fail.
func RecordSample(kind, sensorID string, value float64) {
	now := time.Now().UTC()
	err := config.DB.Exec(`
		INSERT INTO history_buckets
			(kind, sensor_id, bucket_start, value_sum, samples, min_value, max_value, updated_at)
		VALUES (?, ?, ?, ?, 1, ?, ?, ?)
		ON CONFLICT (kind, sensor_id, bucket_start) DO UPDATE SET
			value_sum  = history_buckets.value_sum + EXCLUDED.value_sum,
			samples    = history_buckets.samples + 1,
			min_value  = LEAST(history_buckets.min_value, EXCLUDED.min_value),
			max_value  = GREATEST(history_buckets.max_value, EXCLUDED.max_value),
			updated_at = EXCLUDED.updated_at`,
		kind, sensorID, BucketStart(now), value, value, value, now,
	).Error
	if err != nil {
		log.Printf("history: cannot record %s %s: %v", kind, sensorID, err)
	}
}

// StartHistoryJobs starts the online/offline tracker and the daily clean-up.
func StartHistoryJobs() {
	log.Printf("history: keeping %d days, 6-hour averages, offset %s", HistoryDays(), historyOffset())
	go func() {
		cleanHistory()
		trackStatus()
		tracker := time.NewTicker(10 * time.Second)
		cleaner := time.NewTicker(time.Hour)
		defer tracker.Stop()
		defer cleaner.Stop()
		for {
			select {
			case <-tracker.C:
				trackStatus()
			case <-cleaner.C:
				cleanHistory()
			}
		}
	}()
}

// cleanHistory deletes data older than the retention window. It removes whole
// days, so when a new day starts the oldest day disappears.
func cleanHistory() {
	cutoff := HistoryCutoff(time.Now())
	if err := config.DB.Where("bucket_start < ?", cutoff).Delete(&models.HistoryBucket{}).Error; err != nil {
		log.Printf("history: clean buckets failed: %v", err)
	}
	if err := config.DB.Where("ended_at IS NOT NULL AND ended_at < ?", cutoff).Delete(&models.StatusPeriod{}).Error; err != nil {
		log.Printf("history: clean periods failed: %v", err)
	}
}

// trackStatus opens and closes online/offline periods. A sensor that has never
// reported is skipped. An offline period starts at the sensor's last report.
func trackStatus() {
	var open []models.StatusPeriod
	if err := config.DB.Where("ended_at IS NULL").Find(&open).Error; err != nil {
		log.Printf("history: load open periods failed: %v", err)
		return
	}
	openByID := make(map[string]models.StatusPeriod, len(open))
	for _, p := range open {
		openByID[p.SensorID] = p
	}

	var pressure []models.PressureReading
	if err := config.DB.Find(&pressure).Error; err != nil {
		log.Printf("history: load pressure failed: %v", err)
		return
	}
	for _, r := range pressure {
		if r.SensorID != config.Sensor1ID {
			continue
		}
		updatePeriod("pressure", r.SensorID, r.LastSeen, openByID)
	}

	var temps []models.TemperatureReading
	if err := config.DB.Find(&temps).Error; err != nil {
		log.Printf("history: load temperature failed: %v", err)
		return
	}
	for _, r := range temps {
		updatePeriod("temperature", r.SensorID, r.LastSeen, openByID)
	}
}

func updatePeriod(kind, sensorID string, lastSeen *time.Time, openByID map[string]models.StatusPeriod) {
	if lastSeen == nil {
		return
	}
	seen := lastSeen.UTC()
	online := models.IsOnline(&seen)
	cur, ok := openByID[sensorID]

	if !ok {
		p := models.StatusPeriod{Kind: kind, SensorID: sensorID, Online: online, StartedAt: seen}
		if err := config.DB.Create(&p).Error; err != nil {
			log.Printf("history: open period failed: %v", err)
		}
		return
	}
	if cur.Online == online {
		return
	}

	if online {
		log.Printf("esp32: %s %s back ONLINE, data received at %s",
			kind, sensorID, seen.Format(time.RFC3339))
	} else {
		log.Printf("esp32: %s %s OFFLINE, no data since %s",
			kind, sensorID, seen.Format(time.RFC3339))
	}

	at := seen
	if at.Before(cur.StartedAt) {
		at = cur.StartedAt
	}
	if err := config.DB.Model(&models.StatusPeriod{}).Where("id = ?", cur.ID).Update("ended_at", at).Error; err != nil {
		log.Printf("history: close period failed: %v", err)
		return
	}
	p := models.StatusPeriod{Kind: kind, SensorID: sensorID, Online: online, StartedAt: at}
	if err := config.DB.Create(&p).Error; err != nil {
		log.Printf("history: open period failed: %v", err)
	}
}
