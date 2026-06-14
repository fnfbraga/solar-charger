package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// WeatherClient fetches cloud cover and solar radiation forecasts from Open-Meteo (free, no API key required).
type WeatherClient struct {
	latitude  float64
	longitude float64
	mu        sync.RWMutex

	// Cached forecast data
	cloudCoverByHour map[int]float64    // hour (0-23) -> cloud cover % (today only, for quick access)
	radiationByHour  map[int]float64    // hour (0-23) -> shortwave radiation W/m² (today only)
	forecastEntries  []forecastEntry    // full 2-day time-keyed forecast for forward scanning
	lastFetch        time.Time
	cacheDuration    time.Duration
}

// forecastEntry holds one hourly forecast data point with full timestamp.
type forecastEntry struct {
	Time      time.Time
	Radiation float64 // W/m²
	Clouds    float64 // 0-100%
}

type openMeteoResponse struct {
	Timezone         string `json:"timezone"`
	UTCOffsetSeconds int    `json:"utc_offset_seconds"`
	Hourly struct {
		Time               []string  `json:"time"`
		CloudCover         []float64 `json:"cloud_cover"`
		ShortwaveRadiation []float64 `json:"shortwave_radiation"`
	} `json:"hourly"`
}

// NewWeatherClient creates a weather client for the given coordinates.
func NewWeatherClient(latitude, longitude float64) *WeatherClient {
	return &WeatherClient{
		latitude:         latitude,
		longitude:        longitude,
		cloudCoverByHour: make(map[int]float64),
		radiationByHour:  make(map[int]float64),
		cacheDuration:    30 * time.Minute,
	}
}

// GetCloudCover returns the cloud cover percentage (0-100) for the current hour.
// Returns -1 if data is unavailable (caller should treat as unknown/neutral).
func (w *WeatherClient) GetCloudCover() float64 {
	w.mu.RLock()
	stale := w.lastFetch.IsZero() || time.Since(w.lastFetch) > w.cacheDuration
	w.mu.RUnlock()

	if stale {
		if err := w.fetchForecast(); err != nil {
			log.Printf("[WEATHER] Error fetching forecast: %v", err)
			return -1
		}
	}

	w.mu.RLock()
	defer w.mu.RUnlock()

	hour := time.Now().Hour()
	if cover, ok := w.cloudCoverByHour[hour]; ok {
		return cover
	}
	return -1
}

// GetUpcomingCloudCover returns average cloud cover for the next N hours.
// Useful for predicting whether solar will improve or decline.
func (w *WeatherClient) GetUpcomingCloudCover(hours int) float64 {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if len(w.cloudCoverByHour) == 0 {
		return -1
	}

	currentHour := time.Now().Hour()
	sum := 0.0
	count := 0
	for i := 0; i < hours; i++ {
		h := (currentHour + i) % 24
		if cover, ok := w.cloudCoverByHour[h]; ok {
			sum += cover
			count++
		}
	}

	if count == 0 {
		return -1
	}
	return sum / float64(count)
}

func (w *WeatherClient) fetchForecast() error {
	url := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&hourly=cloud_cover,shortwave_radiation&timezone=auto&forecast_days=2",
		w.latitude, w.longitude,
	)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}

	var data openMeteoResponse
	if err := json.Unmarshal(body, &data); err != nil {
		return fmt.Errorf("failed to parse JSON: %w", err)
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	w.cloudCoverByHour = make(map[int]float64)
	w.radiationByHour = make(map[int]float64)
	w.forecastEntries = nil

	now := time.Now()
	todayYear, todayMonth, todayDay := now.Date()

	loc := time.FixedZone(data.Timezone, data.UTCOffsetSeconds)

	for i, timeStr := range data.Hourly.Time {
		t, err := time.ParseInLocation("2006-01-02T15:04", timeStr, loc)
		if err != nil {
			continue
		}

		var radiation, clouds float64
		if i < len(data.Hourly.CloudCover) {
			clouds = data.Hourly.CloudCover[i]
		}
		if i < len(data.Hourly.ShortwaveRadiation) {
			radiation = data.Hourly.ShortwaveRadiation[i]
		}

		// Populate today-only hour maps (for existing methods)
		tYear, tMonth, tDay := t.Date()
		if tYear == todayYear && tMonth == todayMonth && tDay == todayDay {
			w.cloudCoverByHour[t.Hour()] = clouds
			w.radiationByHour[t.Hour()] = radiation
		}

		// Populate full time-keyed slice (for forward scanning across days)
		w.forecastEntries = append(w.forecastEntries, forecastEntry{
			Time:      t,
			Radiation: radiation,
			Clouds:    clouds,
		})
	}

	w.lastFetch = time.Now()
	log.Printf("[WEATHER] Forecast updated: %d hourly entries cached (%d today, %d total)",
		len(w.cloudCoverByHour), len(w.cloudCoverByHour), len(w.forecastEntries))
	return nil
}

// NextSolarWindow scans the 2-day forecast to find the next hour with meaningful
// solar radiation (above minRadiation W/m²). Returns the time and a human-readable
// label. Returns zero time if no solar window is found in the forecast range.
func (w *WeatherClient) NextSolarWindow(minRadiation float64) (time.Time, string) {
	w.mu.RLock()
	stale := w.lastFetch.IsZero() || time.Since(w.lastFetch) > w.cacheDuration
	w.mu.RUnlock()

	if stale {
		if err := w.fetchForecast(); err != nil {
			return time.Time{}, ""
		}
	}

	w.mu.RLock()
	defer w.mu.RUnlock()

	now := time.Now()
	todayYear, todayMonth, todayDay := now.Date()

	for _, entry := range w.forecastEntries {
		// Only look at future hours
		if entry.Time.Before(now.Truncate(time.Hour)) {
			continue
		}
		if entry.Radiation >= minRadiation {
			entryYear, entryMonth, entryDay := entry.Time.Date()
			if entryYear == todayYear && entryMonth == todayMonth && entryDay == todayDay {
				return entry.Time, fmt.Sprintf("Today ~%02d:00", entry.Time.Hour())
			}
			return entry.Time, fmt.Sprintf("Tomorrow ~%02d:00", entry.Time.Hour())
		}
	}

	return time.Time{}, "No solar expected in forecast range"
}

// ForecastChargingStart predicts the earliest hour today when solar surplus should
// exceed the given threshold. It uses the current PV output and solar radiation
// to derive a system efficiency factor, then applies it to forecasted radiation.
//
// Returns the predicted start time as a formatted string, or a status message
// if charging is not expected (e.g., "No charging expected today").
func (w *WeatherClient) ForecastChargingStart(currentPV float64, currentLoad float64, startThreshold float64) string {
	w.mu.RLock()
	stale := w.lastFetch.IsZero() || time.Since(w.lastFetch) > w.cacheDuration
	w.mu.RUnlock()

	if stale {
		if err := w.fetchForecast(); err != nil {
			return "Forecast unavailable"
		}
	}

	w.mu.RLock()
	defer w.mu.RUnlock()

	if len(w.radiationByHour) == 0 {
		return "Forecast unavailable"
	}

	now := time.Now()
	currentHour := now.Hour()

	// Calculate system efficiency: how many watts of PV per W/m² of radiation
	// This accounts for panel size, orientation, inverter efficiency, etc.
	currentRadiation, hasCurrentRadiation := w.radiationByHour[currentHour]
	var efficiency float64
	if hasCurrentRadiation && currentRadiation > 50 && currentPV > 100 {
		// We have enough data to calculate a meaningful efficiency
		efficiency = currentPV / currentRadiation // W_pv per W/m²
	} else {
		// Fallback: use a reasonable default for a typical residential system
		// ~5kWp system produces ~5000W at ~1000 W/m² -> efficiency ~5.0
		efficiency = 5.0
	}

	// Scan future hours to find when surplus exceeds threshold
	// Start from next hour (current hour is already partially elapsed)
	startH := currentHour + 1
	if currentPV > 100 && currentLoad > 0 {
		// If we have current PV data, also check the current hour
		predictedSurplus := currentPV - currentLoad
		if predictedSurplus >= startThreshold {
			return "Now (conditions met)"
		}
	}

	for h := startH; h <= 20; h++ { // No point checking past 20:00
		radiation, ok := w.radiationByHour[h]
		if !ok {
			continue
		}

		predictedPV := radiation * efficiency
		predictedSurplus := predictedPV - currentLoad

		if predictedSurplus >= startThreshold {
			return fmt.Sprintf("Today ~%02d:00", h)
		}
	}

	return "Not expected today"
}

// HourlyForecast holds the forecast data for a single hour, ready for UI rendering.
type HourlyForecast struct {
	Hour           int     // 0-23
	HourLabel      string  // "14:00"
	Radiation      float64 // W/m²
	CloudCover     float64 // 0-100%
	PredictedPV    float64 // Watts
	PredictedSurplus float64 // Watts (PV - load)
	MeetsThreshold bool    // Whether surplus >= start threshold
	BarHeight      float64 // 0-100% for CSS rendering
	IsCurrent      bool    // Whether this is the current hour
}

// GetHourlyForecast returns forecast data for remaining daylight hours (now through 20:00).
// Each entry includes predicted PV output, surplus, and whether charging threshold is met.
func (w *WeatherClient) GetHourlyForecast(currentPV float64, currentLoad float64, startThreshold float64) []HourlyForecast {
	w.mu.RLock()
	stale := w.lastFetch.IsZero() || time.Since(w.lastFetch) > w.cacheDuration
	w.mu.RUnlock()

	if stale {
		if err := w.fetchForecast(); err != nil {
			return nil
		}
	}

	w.mu.RLock()
	defer w.mu.RUnlock()

	if len(w.radiationByHour) == 0 {
		return nil
	}

	currentHour := time.Now().Hour()

	// Calculate system efficiency
	currentRadiation, hasCurrentRadiation := w.radiationByHour[currentHour]
	var efficiency float64
	if hasCurrentRadiation && currentRadiation > 50 && currentPV > 100 {
		efficiency = currentPV / currentRadiation
	} else {
		efficiency = 5.0
	}

	// Find max radiation for bar height scaling
	var maxRadiation float64
	for h := currentHour; h <= 20; h++ {
		if rad, ok := w.radiationByHour[h]; ok && rad > maxRadiation {
			maxRadiation = rad
		}
	}
	if maxRadiation < 1 {
		maxRadiation = 1 // prevent division by zero
	}

	var forecasts []HourlyForecast
	for h := currentHour; h <= 20; h++ {
		radiation, ok := w.radiationByHour[h]
		if !ok {
			continue
		}

		cloudCover := 0.0
		if cc, ok := w.cloudCoverByHour[h]; ok {
			cloudCover = cc
		}

		predictedPV := radiation * efficiency
		predictedSurplus := predictedPV - currentLoad

		forecasts = append(forecasts, HourlyForecast{
			Hour:             h,
			HourLabel:        fmt.Sprintf("%02d:00", h),
			Radiation:        radiation,
			CloudCover:       cloudCover,
			PredictedPV:      predictedPV,
			PredictedSurplus: predictedSurplus,
			MeetsThreshold:   predictedSurplus >= startThreshold,
			BarHeight:        (radiation / maxRadiation) * 100.0,
			IsCurrent:        h == currentHour,
		})
	}

	return forecasts
}
