package config

import "fmt"

// TemperatureSensorCount is the number of DS18B20 temperature sensors in the farm.
const TemperatureSensorCount = 19

// TemperatureSensorID returns the ID for sensor n (1-based), e.g. "temperature_sensor_01".
func TemperatureSensorID(n int) string {
	return fmt.Sprintf("temperature_sensor_%02d", n)
}

// TemperatureSensorIDs returns all recognized temperature sensor IDs in order.
func TemperatureSensorIDs() []string {
	ids := make([]string, 0, TemperatureSensorCount)
	for i := 1; i <= TemperatureSensorCount; i++ {
		ids = append(ids, TemperatureSensorID(i))
	}
	return ids
}

// IsValidTemperatureSensorID reports whether the sensor ID is recognized.
func IsValidTemperatureSensorID(id string) bool {
	for i := 1; i <= TemperatureSensorCount; i++ {
		if id == TemperatureSensorID(i) {
			return true
		}
	}
	return false
}

// GetTemperatureThresholds returns the safe min/max water temperature in °C
// (TEMP_MIN_C / TEMP_MAX_C in .env). Nil means not configured.
// Read lazily so it works after godotenv has loaded the .env file.
func GetTemperatureThresholds() (min, max *float64) {
	return parseOptionalFloat("TEMP_MIN_C"), parseOptionalFloat("TEMP_MAX_C")
}
