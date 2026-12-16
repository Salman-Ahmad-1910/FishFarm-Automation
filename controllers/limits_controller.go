package controllers

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"fishfarm-backend/config"
	"fishfarm-backend/models"
)

type limitInput struct {
	Min *float64 `json:"min" binding:"required"`
	Max *float64 `json:"max" binding:"required"`
}

type limitResponse struct {
	SensorID   string   `json:"sensor_id"`
	SensorType string   `json:"sensor_type"`
	Unit       string   `json:"unit"`
	Min        *float64 `json:"min"`
	Max        *float64 `json:"max"`
	Source     string   `json:"source"`
	RangeMin   float64  `json:"range_min"`
	RangeMax   float64  `json:"range_max"`
}

// sensorInfo returns the type, unit and allowed value range for a sensor ID.
func sensorInfo(id string) (sensorType, unit string, lo, hi float64, ok bool) {
	switch {
	case config.IsValidSensorID(id):
		return "pressure", "kPa", 0, 250, true
	case config.IsValidTemperatureSensorID(id):
		return "temperature", "C", -55, 125, true
	}
	return "", "", 0, 0, false
}

func buildLimitResponse(id string) limitResponse {
	sensorType, unit, lo, hi, _ := sensorInfo(id)
	min, max, source := models.EffectiveLimits(id)
	return limitResponse{
		SensorID:   id,
		SensorType: sensorType,
		Unit:       unit,
		Min:        min,
		Max:        max,
		Source:     source,
		RangeMin:   lo,
		RangeMax:   hi,
	}
}

// GetLimits handles GET /api/limits (all sensors, pressure first).
func GetLimits(c *gin.Context) {
	ids := []string{config.Sensor1ID, config.Sensor2ID}
	ids = append(ids, config.TemperatureSensorIDs()...)

	data := make([]limitResponse, 0, len(ids))
	for _, id := range ids {
		data = append(data, buildLimitResponse(id))
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// UpdateLimit handles PUT /api/limits/:sensor_id.
func UpdateLimit(c *gin.Context) {
	id := c.Param("sensor_id")
	_, _, lo, hi, ok := sensorInfo(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Unknown sensor ID",
		})
		return
	}

	var in limitInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Both min and max are required numbers",
		})
		return
	}

	min, max := *in.Min, *in.Max
	if min >= max {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Lower limit must be less than the upper limit",
		})
		return
	}
	if min < lo || max > hi {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Limits must be within the sensor range",
		})
		return
	}

	if err := models.SaveLimit(id, min, max); err != nil {
		log.Printf("limits save: %s failed: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to save limits",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Limits saved",
		"data":    buildLimitResponse(id),
	})
}

// ResetLimit handles DELETE /api/limits/:sensor_id.
func ResetLimit(c *gin.Context) {
	id := c.Param("sensor_id")
	if _, _, _, _, ok := sensorInfo(id); !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Unknown sensor ID",
		})
		return
	}
	if err := models.DeleteLimit(id); err != nil {
		log.Printf("limits reset: %s failed: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Failed to reset limits",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Limits reset to default",
		"data":    buildLimitResponse(id),
	})
}
