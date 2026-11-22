// Package services holds background jobs of the backend.
package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"fishfarm-backend/config"
	"fishfarm-backend/fcm"
	"fishfarm-backend/models"
)

const (
	kindPressure    = "pressure"
	kindTemperature = "temperature"
)

var (
	client   *fcm.Client
	clientMu sync.RWMutex
)

// alarmItem is one sensor that is in alarm.
type alarmItem struct {
	ID   string
	Text string
}

type kindState struct {
	active   bool
	lastSent time.Time
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil && v > 0 {
		return v
	}
	return def
}

// StartAlarmWatcher starts the background loop that pushes alarms to phones.
// It never stops the server if push is not configured; it only logs.
func StartAlarmWatcher() {
	if strings.EqualFold(os.Getenv("ALARM_PUSH_ENABLED"), "false") {
		log.Printf("alarm push: disabled (ALARM_PUSH_ENABLED=false)")
		return
	}
	path := os.Getenv("FCM_CREDENTIALS_FILE")
	if path == "" {
		path = "/etc/fishfarm/fcm.json"
	}
	c, err := fcm.NewFromFile(path)
	if err != nil {
		log.Printf("alarm push: DISABLED, cannot load FCM credentials: %v", err)
		return
	}
	clientMu.Lock()
	client = c
	clientMu.Unlock()

	checkEvery := time.Duration(envInt("ALARM_CHECK_SECONDS", 10)) * time.Second
	repeatEvery := time.Duration(envInt("ALARM_REPEAT_SECONDS", 300)) * time.Second
	log.Printf("alarm push: enabled (check every %s, repeat every %s)", checkEvery, repeatEvery)

	go func() {
		states := map[string]*kindState{
			kindPressure:    {},
			kindTemperature: {},
		}
		ticker := time.NewTicker(checkEvery)
		defer ticker.Stop()
		for {
			for _, kind := range []string{kindPressure, kindTemperature} {
				tick(kind, states[kind], repeatEvery)
			}
			<-ticker.C
		}
	}()
}

func tick(kind string, st *kindState, repeatEvery time.Duration) {
	items, err := alarmItems(kind)
	if err != nil {
		log.Printf("alarm push: %s check failed: %v", kind, err)
		return
	}
	active := len(items) > 0
	switch {
	case active && (!st.active || time.Since(st.lastSent) >= repeatEvery):
		st.active = true
		st.lastSent = time.Now()
		ids := make([]string, 0, len(items))
		texts := make([]string, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ID)
			texts = append(texts, it.Text)
		}
		// The phone filters "sensors" by its own per-sensor alarm switches and
		// builds the notification text from "items" (same order, '|' separated).
		broadcast(map[string]string{
			"type":    "alarm",
			"kind":    kind,
			"title":   alarmTitle(kind, len(items)),
			"body":    alarmBody(texts),
			"count":   strconv.Itoa(len(items)),
			"sensors": strings.Join(ids, ","),
			"items":   strings.Join(texts, "|"),
		}, 10*time.Minute)
	case !active && st.active:
		st.active = false
		broadcast(map[string]string{"type": "clear", "kind": kind}, 2*time.Minute)
	}
}

func alarmTitle(kind string, n int) string {
	name := "Pressure"
	if kind == kindTemperature {
		name = "Temperature"
	}
	return fmt.Sprintf("%s alarm (%d)", name, n)
}

func alarmBody(items []string) string {
	const maxShown = 3
	if len(items) <= maxShown {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s +%d more", strings.Join(items[:maxShown], ", "), len(items)-maxShown)
}

func isAlarm(status string) bool {
	return status != "NORMAL" && status != "NOT_CONFIGURED"
}

// neverReported is true for a sensor that is "offline" only because it has
// never sent any data (not connected / not installed). It does not alarm;
// a sensor that reported before and then went silent still does.
func neverReported(status string, lastSeen *time.Time) bool {
	return status == "SENSOR_OFFLINE" && lastSeen == nil
}

func describe(sensorID, status string) string {
	label := strings.ReplaceAll(sensorID, "_sensor_", " ")
	return fmt.Sprintf("%s: %s", label, strings.ToLower(strings.ReplaceAll(status, "_", " ")))
}

// alarmItems returns one text line for every sensor of the kind that is in alarm.
func alarmItems(kind string) ([]alarmItem, error) {
	items := []alarmItem{}
	if kind == kindPressure {
		var readings []models.PressureReading
		if err := config.DB.Find(&readings).Error; err != nil {
			return nil, err
		}
		byID := map[string]models.PressureReading{}
		for _, r := range readings {
			byID[r.SensorID] = r
		}
		// Only pressure sensor 01 is in use.
		for _, id := range []string{config.Sensor1ID} {
			r := byID[id]
			status := models.CalculateAlarmStatus(id, r.PressureKPa, utc(r.LastSeen))
			if isAlarm(status) && !neverReported(status, r.LastSeen) {
				items = append(items, alarmItem{ID: id, Text: describe(id, status)})
			}
		}
		return items, nil
	}

	var readings []models.TemperatureReading
	if err := config.DB.Find(&readings).Error; err != nil {
		return nil, err
	}
	byID := map[string]models.TemperatureReading{}
	for _, r := range readings {
		byID[r.SensorID] = r
	}
	for _, id := range config.TemperatureSensorIDs() {
		r := byID[id]
		status := models.CalculateTemperatureAlarmStatus(id, r.TemperatureC, utc(r.LastSeen))
		if isAlarm(status) && !neverReported(status, r.LastSeen) {
			items = append(items, alarmItem{ID: id, Text: describe(id, status)})
		}
	}
	return items, nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// ErrPushNotConfigured is returned when FCM credentials were not loaded.
var ErrPushNotConfigured = errors.New("push notifications are not configured on the server")

// Broadcast sends one data message to every registered phone.
// It returns how many phones accepted it.
func Broadcast(data map[string]string, ttl time.Duration) (int, error) {
	clientMu.RLock()
	c := client
	clientMu.RUnlock()
	if c == nil {
		return 0, ErrPushNotConfigured
	}
	var tokens []models.DeviceToken
	if err := config.DB.Find(&tokens).Error; err != nil {
		return 0, err
	}
	sent := 0
	for _, t := range tokens {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := c.Send(ctx, t.Token, data, ttl)
		cancel()
		switch {
		case err == nil:
			sent++
		case errors.Is(err, fcm.ErrUnregistered):
			config.DB.Delete(&models.DeviceToken{}, t.ID)
			log.Printf("alarm push: removed dead device token id=%d", t.ID)
		default:
			log.Printf("alarm push: send to device id=%d failed: %v", t.ID, err)
		}
	}
	return sent, nil
}

func broadcast(data map[string]string, ttl time.Duration) {
	n, err := Broadcast(data, ttl)
	if err != nil {
		log.Printf("alarm push: %s %s not sent: %v", data["type"], data["kind"], err)
		return
	}
	log.Printf("alarm push: %s %s sent to %d device(s)", data["type"], data["kind"], n)
}
