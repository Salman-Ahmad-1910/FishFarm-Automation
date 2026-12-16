package controllers

import (
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"fishfarm-backend/config"
	"fishfarm-backend/models"
	"fishfarm-backend/services"
)

type historyPoint struct {
	Start   time.Time `json:"start"`
	Avg     float64   `json:"avg"`
	Min     float64   `json:"min"`
	Max     float64   `json:"max"`
	Samples int       `json:"samples"`
}

type historySeries struct {
	SensorID string         `json:"sensor_id"`
	Points   []historyPoint `json:"points"`
}

func parseDays(c *gin.Context) int {
	max := services.HistoryDays()
	days, err := strconv.Atoi(c.DefaultQuery("days", strconv.Itoa(max)))
	if err != nil || days < 1 || days > max {
		return max
	}
	return days
}

func sensorOrder() map[string]int {
	order := map[string]int{config.Sensor1ID: 0}
	for i, id := range config.TemperatureSensorIDs() {
		order[id] = i + 1
	}
	return order
}

// GetHistoryReadings handles GET /api/history/readings?kind=pressure|temperature&days=15.
// It returns the 6-hour averages of every sensor of that kind.
func GetHistoryReadings(c *gin.Context) {
	kind := strings.ToLower(c.DefaultQuery("kind", "pressure"))
	if kind != "pressure" && kind != "temperature" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "kind must be pressure or temperature"})
		return
	}
	days := parseDays(c)
	cutoff := services.HistoryCutoff(time.Now())
	if from := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour); days < services.HistoryDays() && from.After(cutoff) {
		cutoff = services.BucketStart(from)
	}

	var rows []models.HistoryBucket
	if err := config.DB.Where("kind = ? AND bucket_start >= ?", kind, cutoff).
		Order("sensor_id ASC, bucket_start ASC").Find(&rows).Error; err != nil {
		log.Printf("history readings (%s): database error: %v", kind, err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Database error"})
		return
	}

	order := sensorOrder()
	bySensor := map[string]*historySeries{}
	list := make([]*historySeries, 0)
	for _, r := range rows {
		if _, ok := order[r.SensorID]; !ok {
			continue
		}
		s, ok := bySensor[r.SensorID]
		if !ok {
			s = &historySeries{SensorID: r.SensorID, Points: []historyPoint{}}
			bySensor[r.SensorID] = s
			list = append(list, s)
		}
		avg := 0.0
		if r.Samples > 0 {
			avg = r.ValueSum / float64(r.Samples)
		}
		s.Points = append(s.Points, historyPoint{
			Start: r.BucketStart.UTC(), Avg: avg, Min: r.MinValue, Max: r.MaxValue, Samples: r.Samples,
		})
	}
	sort.Slice(list, func(i, j int) bool { return order[list[i].SensorID] < order[list[j].SensorID] })

	unit := "kPa"
	if kind == "temperature" {
		unit = "C"
	}
	c.JSON(http.StatusOK, gin.H{
		"success":      true,
		"kind":         kind,
		"unit":         unit,
		"bucket_hours": 6,
		"days":         days,
		"data":         list,
	})
}

type statusPeriodOut struct {
	Online  bool       `json:"online"`
	Start   time.Time  `json:"start"`
	End     *time.Time `json:"end"`
	Seconds int64      `json:"seconds"`
}

type statusSensorOut struct {
	SensorID       string            `json:"sensor_id"`
	Kind           string            `json:"kind"`
	IsOnline       bool              `json:"is_online"`
	Since          time.Time         `json:"since"`
	OnlineSeconds  int64             `json:"online_seconds"`
	OfflineSeconds int64             `json:"offline_seconds"`
	OfflineCount   int               `json:"offline_count"`
	Periods        []statusPeriodOut `json:"periods"`
}

// GetHistoryStatus handles GET /api/history/status?days=15&sensor_id=optional.
// It returns, per sensor, how long it was online and offline. Without
// sensor_id only the 10 newest periods per sensor are listed; with it, all.
func GetHistoryStatus(c *gin.Context) {
	days := parseDays(c)
	only := c.Query("sensor_id")
	now := time.Now().UTC()
	windowStart := now.Add(-time.Duration(days) * 24 * time.Hour)

	q := config.DB.Where("ended_at IS NULL OR ended_at >= ?", windowStart)
	if only != "" {
		q = q.Where("sensor_id = ?", only)
	}
	var rows []models.StatusPeriod
	if err := q.Order("sensor_id ASC, started_at ASC").Find(&rows).Error; err != nil {
		log.Printf("history status: database error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Database error"})
		return
	}

	order := sensorOrder()
	bySensor := map[string]*statusSensorOut{}
	list := make([]*statusSensorOut, 0)
	for _, p := range rows {
		if _, ok := order[p.SensorID]; !ok {
			continue
		}
		s, ok := bySensor[p.SensorID]
		if !ok {
			s = &statusSensorOut{SensorID: p.SensorID, Kind: p.Kind, Periods: []statusPeriodOut{}}
			bySensor[p.SensorID] = s
			list = append(list, s)
		}
		start := p.StartedAt.UTC()
		end := now
		if p.EndedAt != nil {
			end = p.EndedAt.UTC()
		}
		from := start
		if from.Before(windowStart) {
			from = windowStart
		}
		secs := int64(end.Sub(from).Seconds())
		if secs < 0 {
			secs = 0
		}
		if p.Online {
			s.OnlineSeconds += secs
		} else {
			s.OfflineSeconds += secs
			s.OfflineCount++
		}
		if p.EndedAt == nil {
			s.IsOnline = p.Online
			s.Since = start
		}
		var endOut *time.Time
		if p.EndedAt != nil {
			e := p.EndedAt.UTC()
			endOut = &e
		}
		s.Periods = append(s.Periods, statusPeriodOut{Online: p.Online, Start: start, End: endOut, Seconds: int64(end.Sub(start).Seconds())})
	}

	// Newest first, and trim the list unless one sensor was asked for.
	for _, s := range list {
		for i, j := 0, len(s.Periods)-1; i < j; i, j = i+1, j-1 {
			s.Periods[i], s.Periods[j] = s.Periods[j], s.Periods[i]
		}
		if only == "" && len(s.Periods) > 10 {
			s.Periods = s.Periods[:10]
		}
	}
	sort.Slice(list, func(i, j int) bool { return order[list[i].SensorID] < order[list[j].SensorID] })

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"days":    days,
		"data":    list,
	})
}
