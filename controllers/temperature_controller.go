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

// EnsureTemperatureSensorRecords makes sure all temperature sensor rows exist.
func EnsureTemperatureSensorRecords() error {
	for _, id := range config.TemperatureSensorIDs() {
		var rec models.TemperatureReading
		err := config.DB.Where("sensor_id = ?", id).First(&rec).Error
		if err == gorm.ErrRecordNotFound {
			rec = models.TemperatureReading{
				SensorID:     id,
				TemperatureC: nil,
				Unit:         "C",
				AlarmStatus:  "SENSOR_OFFLINE",
				LastSeen:     nil,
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

// ReceiveTemperature handles POST /api/temperature.
func ReceiveTemperature(c *gin.Context) {
	var req models.TemperatureRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("temperature post: rejected malformed JSON from %s: %v", c.ClientIP(), err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Malformed JSON request",
		})
		return
	}

	if !config.IsValidTemperatureSensorID(req.SensorID) {
		log.Printf("temperature post: rejected unknown sensor_id %q from %s", req.SensorID, c.ClientIP())
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Unknown sensor ID",
		})
		return
	}

	if req.TemperatureC == nil {
		log.Printf("temperature post: %s missing temperature_c from %s", req.SensorID, c.ClientIP())
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "temperature_c is required",
		})
		return
	}

	temp := *req.TemperatureC
	// DS18B20 range is -55..125 °C. -127 means the sensor is disconnected
	// and exactly 85 is its power-on default, so neither is a real reading.
	if temp == -127 {
		log.Printf("temperature post: %s rejected disconnected sensor reading -127 from %s", req.SensorID, c.ClientIP())
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Sensor disconnected (-127 reading)",
		})
		return
	}
	if temp == 85 {
		log.Printf("temperature post: %s rejected DS18B20 power-on default 85 C from %s", req.SensorID, c.ClientIP())
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Ignoring DS18B20 power-on default reading (85 C)",
		})
		return
	}
	if temp < -55 || temp > 125 {
		log.Printf("temperature post: %s rejected out-of-range value %.2f from %s", req.SensorID, temp, c.ClientIP())
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Temperature outside DS18B20 range (-55 to 125 C)",
		})
		return
	}

	now := time.Now().UTC()
	status := models.CalculateTemperatureAlarmStatus(req.SensorID, req.TemperatureC, &now)

	var reading models.TemperatureReading
	res := config.DB.Where("sensor_id = ?", req.SensorID).First(&reading)
	if res.Error == gorm.ErrRecordNotFound {
		reading = models.TemperatureReading{
			SensorID:     req.SensorID,
			TemperatureC: req.TemperatureC,
			Unit:         "C",
			AlarmStatus:  status,
			LastSeen:     &now,
		}
		if err := config.DB.Create(&reading).Error; err != nil {
			log.Printf("temperature post: %s failed to store reading: %v", req.SensorID, err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to store reading",
			})
			return
		}
	} else if res.Error != nil {
		log.Printf("temperature post: %s database lookup failed: %v", req.SensorID, res.Error)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Database error",
		})
		return
	} else {
		reading.TemperatureC = req.TemperatureC
		reading.Unit = "C"
		reading.AlarmStatus = status
		reading.LastSeen = &now
		if err := config.DB.Save(&reading).Error; err != nil {
			log.Printf("temperature post: %s failed to update reading: %v", req.SensorID, err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "Failed to update reading",
			})
			return
		}
	}

	services.RecordSample("temperature", req.SensorID, temp)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Temperature reading updated successfully",
		"data": models.TemperaturePostData{
			SensorID:     req.SensorID,
			TemperatureC: temp,
			Unit:         "C",
			AlarmStatus:  status,
			LastSeen:     &now,
		},
	})
}

// currentTemperatures builds the response for all temperature sensors, in order.
func currentTemperatures() ([]models.CurrentTemperatureResponse, error) {
	var readings []models.TemperatureReading
	if err := config.DB.Find(&readings).Error; err != nil {
		return nil, err
	}

	byID := make(map[string]models.TemperatureReading, len(readings))
	for _, r := range readings {
		byID[r.SensorID] = r
	}

	data := make([]models.CurrentTemperatureResponse, 0, config.TemperatureSensorCount)
	for _, id := range config.TemperatureSensorIDs() {
		var temp *float64
		var lastSeen *time.Time
		if r, ok := byID[id]; ok {
			temp = r.TemperatureC
			if r.LastSeen != nil {
				t := r.LastSeen.UTC()
				lastSeen = &t
			}
		}
		status := models.CalculateTemperatureAlarmStatus(id, temp, lastSeen)
		if status == "SENSOR_OFFLINE" {
			// Offline sensors report 0 so the app reading drops to zero.
			zero := 0.0
			temp = &zero
		}
		data = append(data, models.CurrentTemperatureResponse{
			SensorID:     id,
			TemperatureC: temp,
			Unit:         "C",
			AlarmStatus:  status,
			IsOnline:     models.IsOnline(lastSeen),
			LastSeen:     lastSeen,
		})
	}
	return data, nil
}

// GetCurrentTemperature handles GET /api/temperature/current.
func GetCurrentTemperature(c *gin.Context) {
	data, err := currentTemperatures()
	if err != nil {
		log.Printf("temperature get current: database error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Database error",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// GetTemperatureAlarms handles GET /api/temperature/alarms.
func GetTemperatureAlarms(c *gin.Context) {
	all, err := currentTemperatures()
	if err != nil {
		log.Printf("temperature get alarms: database error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Database error",
		})
		return
	}

	data := make([]models.CurrentTemperatureResponse, 0)
	for _, item := range all {
		if item.AlarmStatus != "NORMAL" {
			data = append(data, item)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success":            true,
		"data":               data,
		"count":              len(data),
		"active_alarm_count": len(data),
	})
}
