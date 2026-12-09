package controllers

import (
	"math"
	"os"
	"strconv"
	"sync"
)

// spikeFilter throws away one-off wrong pressure readings (a noisy ADC sample
// or a damaged LoRa packet). A reading that jumps far from the last accepted
// value is only believed when several readings in a row agree with each other,
// so a real change is accepted after a few packets while a single glitch never
// reaches the app, the alarms or the history.
type spikeFilter struct {
	mu      sync.Mutex
	last    map[string]float64
	pending map[string][]float64
}

var pressureSpikes = &spikeFilter{
	last:    map[string]float64{},
	pending: map[string][]float64{},
}

func envFloat(key string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(key), 64); err == nil && v > 0 {
		return v
	}
	return def
}

func envPositiveInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil && v > 0 {
		return v
	}
	return def
}

// Check returns the value to store and whether the reading was held back as a
// suspected spike. prev is the last stored value (used after a restart).
func (f *spikeFilter) Check(sensorID string, v float64, prev *float64) (float64, bool) {
	threshold := envFloat("PRESSURE_SPIKE_KPA", 8)
	confirm := envPositiveInt("PRESSURE_SPIKE_CONFIRM", 3)

	f.mu.Lock()
	defer f.mu.Unlock()

	last, ok := f.last[sensorID]
	if !ok {
		if prev == nil {
			f.last[sensorID] = v
			return v, false
		}
		last = *prev
	}

	if math.Abs(v-last) <= threshold {
		f.last[sensorID] = v
		delete(f.pending, sensorID)
		return v, false
	}

	list := append(f.pending[sensorID], v)
	if len(list) > confirm {
		list = list[len(list)-confirm:]
	}
	f.pending[sensorID] = list

	if len(list) >= confirm {
		lo, hi := list[0], list[0]
		for _, x := range list {
			lo = math.Min(lo, x)
			hi = math.Max(hi, x)
		}
		if hi-lo <= threshold {
			f.last[sensorID] = v
			delete(f.pending, sensorID)
			return v, false
		}
	}
	f.last[sensorID] = last
	return last, true
}
