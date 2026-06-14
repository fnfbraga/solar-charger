package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"sync"
	"time"
)

type SmartChargingStatus struct {
	Enabled           bool       `json:"enabled"`
	StatusMessage     string     `json:"status_message"`
	Logs              []string   `json:"logs"`
	LastUpdate        time.Time  `json:"last_update"`
	P_PV              float64    `json:"p_pv"`
	P_Grid            float64    `json:"p_grid"`
	P_Load            float64    `json:"p_load"`
	P_Batt            float64    `json:"p_batt"`
	SOC               float64    `json:"soc"`
	CarPower          float64    `json:"car_power"`
	TargetAmps        int        `json:"target_amps"`
	LastPauseTime     time.Time  `json:"last_pause_time"`
	LastAdjustTime    time.Time  `json:"last_adjust_time"`
	InsufficientCount int        `json:"insufficient_count"`
}

type SmartChargingManager struct {
	mu            sync.RWMutex
	status        SmartChargingStatus
	tuyaClient    *TuyaClient
	solarClient   *SolarClient
	weatherClient *WeatherClient
	telegramBot   *TelegramBot
	historyManager *HistoryManager
	stopChan      chan struct{}
	running       bool

	prevVehicleConnected bool
}

var (
	scManager *SmartChargingManager
	scOnce    sync.Once
)

func GetSmartChargingManager(tuyaClient *TuyaClient, solarClient *SolarClient, weatherClient *WeatherClient) *SmartChargingManager {
	scOnce.Do(func() {
		scManager = &SmartChargingManager{
			tuyaClient:     tuyaClient,
			solarClient:    solarClient,
			weatherClient:  weatherClient,
			historyManager: NewHistoryManager(),
			stopChan:       make(chan struct{}),
			status: SmartChargingStatus{
				Enabled:       true,
				StatusMessage: "Smart Charging Mode: Active, evaluating solar surplus...",
				Logs:          []string{},
			},
		}
	})
	return scManager
}

// SetTelegramBot wires the Telegram bot to the manager for notifications.
func (m *SmartChargingManager) SetTelegramBot(bot *TelegramBot) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.telegramBot = bot
}

func (m *SmartChargingManager) ToggleMode(enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.status.Enabled == enabled {
		return
	}

	m.status.Enabled = enabled
	if enabled {
		m.addLog("Smart Charging Mode: ENABLED")
		m.status.StatusMessage = "Smart Charging Mode: Active, evaluating solar surplus..."
	} else {
		m.addLog("Smart Charging Mode: DISABLED (Manual control restored)")
		m.status.StatusMessage = "Smart Charging Mode is disabled"
	}
}

func (m *SmartChargingManager) GetStatus() SmartChargingStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

func (m *SmartChargingManager) addLog(message string) {
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	logLine := fmt.Sprintf("[%s] %s", timestamp, message)
	
	// Print to server standard logs
	log.Printf("[SMART CHARGER] %s", message)

	// Keep last 50 logs in memory
	m.status.Logs = append(m.status.Logs, logLine)
	if len(m.status.Logs) > 50 {
		m.status.Logs = m.status.Logs[len(m.status.Logs)-50:]
	}
}

func (m *SmartChargingManager) Start() {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return
	}
	m.running = true
	m.mu.Unlock()

	go m.workerLoop()
}

func (m *SmartChargingManager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running {
		return
	}
	m.running = false
	close(m.stopChan)
}

func (m *SmartChargingManager) workerLoop() {
	baseInterval := 10 * time.Second
	if riStr := os.Getenv("REFRESH_INTERVAL"); riStr != "" {
		if ri, err := strconv.Atoi(riStr); err == nil {
			if ri < 5 {
				ri = 5
			}
			baseInterval = time.Duration(ri) * time.Second
		}
	}
	maxInterval := 4 * time.Minute
	currentInterval := baseInterval
	consecutiveErrors := 0

	ticker := time.NewTicker(currentInterval)
	defer ticker.Stop()

	log.Printf("Smart Charging Worker: Started background loop (ticking every %s)", baseInterval)

	for {
		select {
		case <-m.stopChan:
			return
		case <-ticker.C:
			m.mu.Lock()
			enabled := m.status.Enabled
			m.mu.Unlock()

			if !enabled {
				continue
			}

			skipSolar := false
			// Solar sleep: skip SolarWeb polling when no sun is expected.
			// Only sleep if we're not currently charging (need to keep monitoring if active).
			if m.weatherClient != nil {
				m.mu.RLock()
				isIdle := m.status.TargetAmps == 0
				m.mu.RUnlock()

				if isIdle {
					// 50 W/m² is the minimum radiation that produces any meaningful PV output
					nextSolar, label := m.weatherClient.NextSolarWindow(50)
					if !nextSolar.IsZero() && time.Until(nextSolar) > 1*time.Hour {
						m.mu.Lock()
						m.status.StatusMessage = fmt.Sprintf("☾ Solar sleep — no sun expected until %s. Skipping SolarWeb polling.", label)
						m.mu.Unlock()
						// Use a longer tick during sleep (2 min) to conserve API calls
						if currentInterval != 2*time.Minute {
							currentInterval = 2 * time.Minute
							ticker.Reset(currentInterval)
							log.Printf("[SMART CHARGER] Solar sleep active — next sun at %s, polling every %s", label, currentInterval)
						}
						skipSolar = true
					} else if label == "No solar expected in forecast range" {
						m.mu.Lock()
						m.status.StatusMessage = "☾ Solar sleep — no solar expected in the next 48 hours."
						m.mu.Unlock()
						if currentInterval != 2*time.Minute {
							currentInterval = 2 * time.Minute
							ticker.Reset(currentInterval)
						}
						skipSolar = true
					} else {
						// Sun is expected within the hour — resume normal polling
						if currentInterval != baseInterval && consecutiveErrors == 0 {
							currentInterval = baseInterval
							ticker.Reset(currentInterval)
							log.Printf("[SMART CHARGER] Sun approaching — resuming %s polling", baseInterval)
						}
					}
				}
			}

			err := m.evaluateSmartCharging(skipSolar)
			if err {
				// Back off on errors to avoid hammering SolarWeb
				consecutiveErrors++
				newInterval := baseInterval * time.Duration(1<<min(consecutiveErrors, 3)) // 30s, 60s, 120s, 240s
				if newInterval > maxInterval {
					newInterval = maxInterval
				}
				if newInterval != currentInterval {
					currentInterval = newInterval
					ticker.Reset(currentInterval)
					log.Printf("[SMART CHARGER] Backing off to %s after %d consecutive errors", currentInterval, consecutiveErrors)
				}
			} else if consecutiveErrors > 0 {
				// Reset to normal interval on success
				consecutiveErrors = 0
				currentInterval = baseInterval
				ticker.Reset(currentInterval)
				log.Printf("[SMART CHARGER] Connection recovered, polling every %s", baseInterval)
			}
		}
	}
}

// evaluateSmartCharging runs one evaluation cycle. Returns true if a fetch error occurred.
func (m *SmartChargingManager) evaluateSmartCharging(skipSolar bool) bool {
	// 1. Fetch Fronius Solarweb Data
	var solarData *SolarData
	var err error
	if !skipSolar {
		solarData, err = m.solarClient.FetchCompareData()
		if err != nil {
			m.mu.Lock()
			m.addLog(fmt.Sprintf("Error fetching Fronius Solar data: %v", err))
			m.status.StatusMessage = "Error: Failed to retrieve Solar.web statistics"
			m.mu.Unlock()
			return true
		}
	} else {
		m.mu.RLock()
		solarData = &SolarData{
			P_PV:   0,
			P_Grid: m.status.P_Grid,
			P_Load: m.status.P_Load,
			P_Batt: m.status.P_Batt,
			SOC:    m.status.SOC,
		}
		m.mu.RUnlock()
	}

	// 2. Fetch Tuya Wallbox properties
	props, err := m.tuyaClient.FetchProperties()
	if err != nil {
		m.mu.Lock()
		m.addLog(fmt.Sprintf("Error fetching Tuya Wallbox properties: %v", err))
		m.status.StatusMessage = "Error: Failed to retrieve Wallbox properties"
		m.mu.Unlock()
		return true
	}

	// 3. Parse Tuya properties
	var isChargingSwitchOn bool
	var currentAmpsLimit int
	var deviceKw float64
	var phaseFlag string
	var deviceState string
	var chargingOperation string
	var aVoltage float64

	for _, prop := range props {
		switch prop.Code {
		case "switch":
			if val, ok := prop.Value.(bool); ok {
				isChargingSwitchOn = val
			}
		case "Set16A":
			if val, ok := prop.Value.(float64); ok {
				currentAmpsLimit = int(val)
			}
		case "DeviceKw":
			if val, ok := prop.Value.(float64); ok {
				if val > 1000 {
					deviceKw = val / 1000.0
				} else {
					deviceKw = val / 10.0
				}
			}
		case "PhaseFlag":
			if val, ok := prop.Value.(string); ok {
				phaseFlag = val
			}
		case "DeviceState":
			if val, ok := prop.Value.(string); ok {
				deviceState = val
			}
		case "ChargingOperation":
			if val, ok := prop.Value.(string); ok {
				chargingOperation = val
			}
		case "A_Voltage":
			if val, ok := prop.Value.(float64); ok {
				aVoltage = val
			}
		}
	}

	// 4. Calculate Phase Factors
	numPhases := 1
	if phaseFlag == "Three phase" || phaseFlag == "Three_phase" || aVoltage > 300 {
		numPhases = 3
	}
	// Allow environment variable override
	if envPhases := os.Getenv("NUM_PHASES"); envPhases != "" {
		if p, err := strconv.Atoi(envPhases); err == nil && (p == 1 || p == 3) {
			numPhases = p
		}
	}

	measuredV := 230.0
	if aVoltage > 0 {
		measuredV = aVoltage
	}

	var ampsToWatts float64
	if numPhases == 3 {
		if measuredV > 300 {
			// Measured voltage is line-to-line (e.g. 400V)
			ampsToWatts = math.Sqrt(3) * measuredV // ~692 W/A for 400V
		} else {
			// Measured voltage is phase-to-neutral (e.g. 230V)
			ampsToWatts = 3.0 * measuredV // ~690 W/A for 230V
		}
	} else {
		// 1-phase charging
		ampsToWatts = measuredV // ~230 W/A for 230V
	}

	// 5. Calculate Surplus Power
	// Use P_PV - |P_Load| as the true solar surplus over home consumption.
	// This treats battery charging power as available surplus, since the Fronius inverter
	// will automatically reduce battery charging when the car starts drawing power.
	// Previously we used grid export (-P_Grid), which ignored power absorbed by the battery.
	carPowerWatts := deviceKw * 1000.0

	// Define charging states:
	// isChargerEnabled = the switch is on (we told the charger to charge)
	// isActuallyCharging = actual power is flowing to the car (DeviceKw > 0.05)
	isChargerEnabled := isChargingSwitchOn || deviceState == "charing" || deviceState == "charging"
	isActuallyCharging := deviceKw > 0.05

	// When the car IS actually drawing power, its draw is included in P_Load,
	// so we add it back to get the true surplus available for the car.
	// If the switch is on but no power is flowing (e.g. car rejected, charger stuck),
	// we do NOT add anything back — the surplus is genuinely just P_PV - P_Load.
	var availableSurplus float64
	if isActuallyCharging {
		availableSurplus = solarData.P_PV - math.Abs(solarData.P_Load) + carPowerWatts
	} else {
		availableSurplus = solarData.P_PV - math.Abs(solarData.P_Load)
	}

	minWatts := 6.0 * ampsToWatts // 1380W for 1-phase, 4140W for 3-phase
	targetAmps := int(math.Floor(availableSurplus / ampsToWatts))

	m.mu.Lock()
	defer m.mu.Unlock()

	// Update live metrics in status
	m.status.P_PV = solarData.P_PV
	m.status.P_Grid = solarData.P_Grid
	m.status.P_Load = solarData.P_Load
	m.status.P_Batt = solarData.P_Batt
	m.status.SOC = solarData.SOC
	m.status.CarPower = carPowerWatts
	m.status.LastUpdate = time.Now()

	// Check vehicle connection state
	vehicleConnected := deviceState != "no_connet" && deviceState != "no_connect" && deviceState != ""

	// Detect transition: disconnected → connected
	if vehicleConnected && !m.prevVehicleConnected {
		m.addLog("Vehicle connected — sending Telegram notification")
		if m.telegramBot != nil {
			go m.telegramBot.SendVehicleConnectedMessage()
		}
	}
	m.prevVehicleConnected = vehicleConnected

	if !vehicleConnected {
		m.status.TargetAmps = 0
		m.status.StatusMessage = "Vehicle disconnected. Plug in vehicle to enable smart charging."
		return false
	}

	// Cooldown evaluation
	cooldownDuration := 5 * time.Minute
	timeSinceLastPause := time.Since(m.status.LastPauseTime)
	cooldownActive := !m.status.LastPauseTime.IsZero() && timeSinceLastPause < cooldownDuration

	if cooldownActive {
		m.status.TargetAmps = 0
		remaining := cooldownDuration - timeSinceLastPause
		m.status.StatusMessage = fmt.Sprintf("Smart Charging paused. Cooldown active (remaining: %s)", remaining.Round(time.Second))
		return false
	}

	// Stabilization: after starting or adjusting the charger, skip evaluation
	// for 30s to let the inverter and sensor readings settle.
	stabilizationPeriod := 30 * time.Second
	timeSinceLastAdjust := time.Since(m.status.LastAdjustTime)
	if !m.status.LastAdjustTime.IsZero() && timeSinceLastAdjust < stabilizationPeriod {
		remaining := stabilizationPeriod - timeSinceLastAdjust
		m.status.StatusMessage = fmt.Sprintf("Stabilizing after charger adjustment (%s remaining)", remaining.Round(time.Second))
		return false
	}

	// Calculate start threshold with dynamic margin based on time-of-day and weather.
	// The margin only applies to the START decision — once charging, minWatts is the floor.
	startThreshold := m.calculateStartThreshold(minWatts)

	// Algorithm Logic
	// To START charging: surplus must exceed startThreshold (minWatts + margin)
	// To KEEP charging: surplus must stay above minWatts (no margin needed)
	// isChargerEnabled = switch is on (intent), isActuallyCharging = power flowing (reality)
	canStart := availableSurplus >= startThreshold
	canContinue := availableSurplus >= minWatts

	if isActuallyCharging && canContinue {
		// Already charging and surplus is sufficient to continue
		if targetAmps > 16 {
			targetAmps = 16
		}

		m.status.TargetAmps = targetAmps
		m.status.InsufficientCount = 0 // reset on good reading

		if targetAmps != currentAmpsLimit {
			m.addLog(fmt.Sprintf("Adjusting charging limit from %d A to %d A based on solar surplus (%.0f W)", currentAmpsLimit, targetAmps, availableSurplus))
			err := m.tuyaClient.SendCommand("Set16A", targetAmps)
			if err != nil {
				m.addLog(fmt.Sprintf("Error adjusting current: %v", err))
				m.status.StatusMessage = "Failed to adjust amperage via Tuya"
			} else {
				m.status.LastAdjustTime = time.Now()
				m.status.StatusMessage = fmt.Sprintf("Surplus sufficient. Adjusting limit to %d A", targetAmps)
			}
		} else {
			m.status.StatusMessage = fmt.Sprintf("Surplus stable. Charging at %d A (surplus: %.1f kW)", targetAmps, availableSurplus/1000.0)
		}
	} else if !isActuallyCharging && canStart {
		// Not actually charging (or charger enabled but idle) and surplus exceeds start threshold — turn ON
		if targetAmps > 16 {
			targetAmps = 16
		}

		m.status.TargetAmps = targetAmps
		m.status.InsufficientCount = 0

	if isChargerEnabled {
			// Switch is on but no power flowing — charger is likely waiting for card swipe
			m.addLog(fmt.Sprintf("Charger enabled but idle (DeviceKw=%.2f, ChargingOp=%s). Sending virtual card swipe via Shadow API", deviceKw, chargingOperation))
			// Set work_mode and amps first
			err := m.tuyaClient.SendMultipleCommands(map[string]interface{}{
				"switch":    true,
				"work_mode": "charge_now",
				"Set16A":    targetAmps,
			})
			if err != nil {
				m.addLog(fmt.Sprintf("Error sending charge_now: %v", err))
				m.status.StatusMessage = "Failed to start charging via Tuya"
			} else {
				// Virtual card swipe via Thing Shadow API — this is how SmartLife does it
				time.Sleep(500 * time.Millisecond)
				if err := m.tuyaClient.SendShadowProperty("RFID", false); err != nil {
					m.addLog(fmt.Sprintf("Error sending virtual card swipe: %v", err))
				} else {
					m.addLog("Virtual card swipe sent via Shadow API (RFID=false)")
				}
				m.status.LastAdjustTime = time.Now()
				m.status.StatusMessage = "Sent charge_now + card swipe. Charger should start."
			}
		} else {
			// Turn ON from off state
			m.addLog(fmt.Sprintf("Sufficient surplus (%.0f W > %.0f W threshold). Starting charger at %d A", availableSurplus, startThreshold, targetAmps))
			err := m.tuyaClient.SendMultipleCommands(map[string]interface{}{
				"switch":    true,
				"work_mode": "charge_now",
				"Set16A":    targetAmps,
			})
			if err != nil {
				m.addLog(fmt.Sprintf("Error turning ON charger: %v", err))
				m.status.StatusMessage = "Failed to start charger via Tuya"
			} else {
				// Virtual card swipe via Thing Shadow API
				time.Sleep(500 * time.Millisecond)
				if err := m.tuyaClient.SendShadowProperty("RFID", false); err != nil {
					m.addLog(fmt.Sprintf("Error sending virtual card swipe: %v", err))
				} else {
					m.addLog("Virtual card swipe sent via Shadow API (RFID=false)")
				}
				m.status.LastAdjustTime = time.Now()
				m.status.StatusMessage = fmt.Sprintf("Surplus sufficient. Charger turned ON at %d A", targetAmps)
			}
		}
	} else {
		// Insufficient surplus
		if isChargerEnabled || isActuallyCharging {
			// Require 3 consecutive insufficient readings (~15s) before actually pausing
			m.status.InsufficientCount++
			if m.status.InsufficientCount >= 3 {
				m.status.TargetAmps = 0
				m.status.InsufficientCount = 0
				m.status.LastPauseTime = time.Now()
				m.addLog(fmt.Sprintf("Insufficient surplus (%.0f W, need %.0f W) sustained for 3 readings. Pausing charging.", availableSurplus, minWatts))

				err := m.tuyaClient.StopCharger()
				if err != nil {
					m.addLog(fmt.Sprintf("Error pausing charger: %v", err))
					m.status.StatusMessage = "Failed to pause charger via Tuya"
				} else {
					m.status.StatusMessage = fmt.Sprintf("Insufficient surplus. Charging paused at %s", m.status.LastPauseTime.Format("15:04:05"))
				}
			} else {
				m.status.StatusMessage = fmt.Sprintf("Surplus dipped to %.0f W (need %.0f W). Monitoring... (%d/3)", availableSurplus, minWatts, m.status.InsufficientCount)
			}
		} else {
			// Keeping it OFF
			m.status.TargetAmps = 0
			m.status.InsufficientCount = 0
			m.status.StatusMessage = fmt.Sprintf("Waiting for solar surplus. Current surplus: %.2f kW, need %.2f kW (start threshold: %.2f kW)", availableSurplus/1000.0, minWatts/1000.0, startThreshold/1000.0)
		}
	}

	// Record history entry
	if m.historyManager != nil && solarData != nil {
		m.historyManager.AddEntry(
			solarData.P_PV,
			solarData.P_Load,
			solarData.P_Batt,
			solarData.SOC,
			carPowerWatts,
			m.status.TargetAmps,
			isActuallyCharging,
		)
	}

	return false
}

// calculateStartThreshold computes a dynamic start threshold based on:
//   - Time of day: morning (before noon) = be patient, afternoon = be aggressive
//   - Weather forecast: clear sky = be patient, cloudy = charge while you can
//
// The margin ranges from ~5% (late afternoon, cloudy) to ~30% (morning, clear sky).
func (m *SmartChargingManager) calculateStartThreshold(minWatts float64) float64 {
	hour := time.Now().Hour()

	// Time-of-day factor: 0.0 (charge now) to 1.0 (be patient)
	// Morning (before noon): more solar coming, be patient
	// Early afternoon (12-15): peak solar, standard
	// Late afternoon (after 15): solar declining, charge while you can
	var timeFactor float64
	switch {
	case hour < 10:
		timeFactor = 1.0 // Early morning: be very patient
	case hour < 12:
		timeFactor = 0.8 // Late morning: fairly patient
	case hour < 15:
		timeFactor = 0.5 // Peak hours: moderate
	case hour < 17:
		timeFactor = 0.2 // Afternoon: getting urgent
	default:
		timeFactor = 0.0 // Evening: charge immediately if possible
	}

	// Weather factor: 0.0 (charge now) to 1.0 (be patient)
	// Clear sky (low cloud cover): more solar coming, be patient
	// Cloudy (high cloud cover): charge while you can
	weatherFactor := 0.5 // neutral default
	if m.weatherClient != nil {
		upcomingClouds := m.weatherClient.GetUpcomingCloudCover(3)
		if upcomingClouds >= 0 {
			// 0% clouds -> factor 1.0 (patient), 100% clouds -> factor 0.0 (urgent)
			weatherFactor = 1.0 - (upcomingClouds / 100.0)
		}
	}

	// Combined factor: average of time and weather, range 0.0-1.0
	combinedFactor := (timeFactor + weatherFactor) / 2.0

	// Map to a margin between 5% and 30% above minWatts
	minMargin := 0.05
	maxMargin := 0.30
	margin := minMargin + (maxMargin-minMargin)*combinedFactor

	return minWatts * (1.0 + margin)
}
