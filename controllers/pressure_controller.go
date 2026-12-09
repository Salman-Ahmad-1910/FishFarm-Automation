package controllers

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"fishfarm-backend/config"
	"fishfarm-backend/models"
	"fishfarm-backend/services"
)

// EnsureSensorRecords makes sure both sensor rows exist (latest-reading only).
func EnsureSensorRecords() error {
	for _, id := range []string{config.Sensor1ID, config.Sensor2ID} {
		var rec models.PressureReading
		err := config.DB.Where("sensor_id = ?", id).First(&rec).Error
		if err == gorm.ErrRecordNotFound {
			now := time.Now().UTC()
			_ = now
			rec = models.PressureReading{
				SensorID:    id,
				PressureKPa: nil,
				Unit:        "kPa",
				AlarmStatus:  "SENSOR_OFFLINE",
				LastSeen:    nil,
			}
			if err := config.DB.Create(&rec).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}

// ReceivePressure handles POST /api/pressure.
func ReceivePressure(c *gin.Context) {
	var req models.PressureRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Malformed JSON request",
		})
		return
	}

	if !config.IsValidSensorID(req.SensorID) {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Unknown sensor ID",
		})
		return
	}

	if req.PressureKPa == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "pressure_kpa is required",
		})
		return
	}

	pressure := *req.PressureKPa
	if pressure < 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Pressure cannot be negative",
		})
		return
	}
	if pressure > 250 {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Pressure exceeds sensor maximum of 250 kPa",
		})
		return
	}

	// Hold back one-off wrong readings: a big jump is only believed when the
	// next readings confirm it. The sensor still counts as online.
	var prevPressure *float64
	var prev models.PressureReading
	if err := config.DB.Where("sensor_id = ?", req.SensorID).First(&prev).Error; err == nil {
		prevPressure = prev.PressureKPa
	}
	if kept, spike := pressureSpikes.Check(req.SensorID, pressure, prevPressure); spike {
		log.Printf("pressure spike ignored: %s sent %.1f kPa, keeping %.1f kPa", req.SensorID, pressure, kept)
		pressure = kept
		req.PressureKPa = &kept
	}

	now := time.Now().UTC()
	status := models.CalculateAlarmStatus(req.SensorID, req.PressureKPa, &now)

	var reading models.PressureReading
	res := config.DB.Where("sensor_id = ?", req.SensorID).First(&reading)
	if res.Error == gorm.ErrRecordNotFound {
		reading = models.PressureReading{
			SensorID:    req.SensorID,
			PressureKPa: req.PressureKPa,
			Unit:        "kPa",
			AlarmStatus: status,
			LastSeen:    &now,
		}
		if err := config.DB.Create(&reading).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to store reading",
			})
			return
		}
	} else if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Database error",
		})
		return
	} else {
		reading.PressureKPa = req.PressureKPa
		reading.Unit = "kPa"
		reading.AlarmStatus = status
		reading.LastSeen = &now
		if err := config.DB.Save(&reading).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to update reading",
			})
			return
		}
	}

	services.RecordSample("pressure", req.SensorID, pressure)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Pressure reading updated successfully",
		"data": models.PostResponseData{
			SensorID:    req.SensorID,
			PressureKPa: pressure,
			Unit:        "kPa",
			AlarmStatus: status,
			LastSeen:    &now,
		},
	})
}

// GetCurrentPressure handles GET /api/pressure/current.
func GetCurrentPressure(c *gin.Context) {
	var readings []models.PressureReading
	if err := config.DB.Find(&readings).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Database error",
		})
		return
	}

	byID := make(map[string]models.PressureReading)
	for _, r := range readings {
		byID[r.SensorID] = r
	}

	now := time.Now().UTC()
	data := make([]models.CurrentPressureResponse, 0, 2)
	for _, id := range []string{config.Sensor1ID, config.Sensor2ID} {
		var pressure *float64
		var lastSeen *time.Time
		if r, ok := byID[id]; ok {
			pressure = r.PressureKPa
			if r.LastSeen != nil {
				t := r.LastSeen.UTC()
				lastSeen = &t
			}
		}
		status := models.CalculateAlarmStatus(id, pressure, lastSeen)
		if status == "SENSOR_OFFLINE" {
			// Offline sensors report 0 so the app reading drops to zero.
			zero := 0.0
			pressure = &zero
		}
		data = append(data, models.CurrentPressureResponse{
			SensorID:    id,
			PressureKPa: pressure,
			Unit:        "kPa",
			AlarmStatus: status,
			IsOnline:    models.IsOnline(lastSeen),
			LastSeen:    lastSeen,
		})
	}
	_ = now

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// GetActiveAlarms handles GET /api/pressure/alarms.
func GetActiveAlarms(c *gin.Context) {
	var readings []models.PressureReading
	if err := config.DB.Find(&readings).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Database error",
		})
		return
	}

	byID := make(map[string]models.PressureReading)
	for _, r := range readings {
		byID[r.SensorID] = r
	}

	data := make([]models.AlarmResponseItem, 0)
	for _, id := range []string{config.Sensor1ID, config.Sensor2ID} {
		var pressure *float64
		var lastSeen *time.Time
		if r, ok := byID[id]; ok {
			pressure = r.PressureKPa
			if r.LastSeen != nil {
				t := r.LastSeen.UTC()
				lastSeen = &t
			}
		}
		status := models.CalculateAlarmStatus(id, pressure, lastSeen)
		if status == "SENSOR_OFFLINE" {
			// Offline sensors report 0 so the app reading drops to zero.
			zero := 0.0
			pressure = &zero
		}
		if status == "NORMAL" {
			continue
		}
		data = append(data, models.AlarmResponseItem{
			SensorID:    id,
			PressureKPa: pressure,
			Unit:        "kPa",
			AlarmStatus: status,
			IsOnline:    models.IsOnline(lastSeen),
			LastSeen:    lastSeen,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success":            true,
		"data":               data,
		"count":              len(data),
		"active_alarm_count": len(data),
	})
}
