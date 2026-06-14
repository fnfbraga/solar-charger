package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

var (
	Endpoint        = "https://openapi.tuyaeu.com" // EU region endpoint
	RefreshInterval = 10
)

// DashboardData holds the formatted fields for rendering the dashboard UI.
type DashboardData struct {
	RefreshInterval   int
	OnlineState       string
	WorkState         string
	WorkStateClass    string
	WorkMode          string
	Switch            bool
	VoltageA          float64
	VoltageB          float64
	VoltageC          float64
	CurrentA          float64
	CurrentB          float64
	CurrentC          float64
	PhaseFlag         string
	Power             float64
	TotalEnergy       float64
	SessionEnergy     float64
	Temperature       float64
	MaxAmperage       string
	AmperageLimit     int
	SwitchLabel       string
	SwitchActionValue bool
	SwitchClass       string

	// Advanced Controls Blueprint Fields
	DelayTime       int
	ChargeTime      int
	RFID            bool
	RFIDLabel       string
	RFIDActionValue bool
	RFIDClass       string

	// Smart Charging Integration Fields
	SmartModeEnabled  bool
	SmartStatusMsg    string
	SolarP_PV         float64
	SolarP_Grid       float64
	SolarP_Load       float64
	SolarSOC          float64
	SolarP_Batt       float64
	SolarTargetAmps   int
	SolarLogs         []string
	SolarGridClass    string
	SolarGridLabel    string
	SolarGridValue    float64
	ForecastedStart   string
	SolarForecast     []HourlyForecast

	// Vehicle Connection Fields
	VehicleConnected bool
	VehicleState     string

	// Telegram Notification Fields
	TelegramConfigured bool
	TelegramStatus     string
	TelegramBotName    string
	TelegramChatCount  int
}

func main() {
	// Load environment variables from .env file
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: failed to load .env file. System environment variables will be used.")
	}

	// Override default Tuya endpoint if set in environment
	if envEndpoint := os.Getenv("TUYA_ENDPOINT"); envEndpoint != "" {
		Endpoint = envEndpoint
	}

	// Parse refresh interval from environment
	if riStr := os.Getenv("REFRESH_INTERVAL"); riStr != "" {
		if ri, err := strconv.Atoi(riStr); err == nil {
			if ri < 5 {
				ri = 5
			}
			RefreshInterval = ri
		}
	}

	// Initialize the Tuya Cloud Client
	client, err := NewTuyaClient()
	if err != nil {
		log.Fatalf("Failed to initialize Tuya Client: %v", err)
	}

	// Initialize the Solar Client
	solarUser := os.Getenv("SOLARWEB_USER")
	solarPass := os.Getenv("SOLARWEB_PASSWORD")
	if solarUser == "" || solarPass == "" {
		log.Println("Warning: SOLARWEB_USER and SOLARWEB_PASSWORD are not set in .env. Solar monitoring will not function.")
	}

	cookiePath := "solarweb_cookies.json"
	if dataDir := os.Getenv("DATA_DIR"); dataDir != "" {
		cookiePath = filepath.Join(dataDir, "solarweb_cookies.json")
		// Ensure directory exists
		if err := os.MkdirAll(dataDir, 0755); err != nil {
			log.Printf("Warning: failed to create DATA_DIR %s: %v", dataDir, err)
		}
	}
	solarClient, err := NewSolarClient(solarUser, solarPass, cookiePath)
	if err != nil {
		log.Printf("Failed to initialize Solar Client: %v", err)
	}

	// Initialize Weather Client (default: Walchwil, Zug, Switzerland)
	lat := 47.10
	lon := 8.52
	if latStr := os.Getenv("LATITUDE"); latStr != "" {
		if l, err := strconv.ParseFloat(latStr, 64); err == nil {
			lat = l
		} else {
			log.Printf("Warning: invalid LATITUDE value in env: %s", latStr)
		}
	}
	if lonStr := os.Getenv("LONGITUDE"); lonStr != "" {
		if l, err := strconv.ParseFloat(lonStr, 64); err == nil {
			lon = l
		} else {
			log.Printf("Warning: invalid LONGITUDE value in env: %s", lonStr)
		}
	}
	weatherClient := NewWeatherClient(lat, lon)

	// Initialize and start Smart Charging Manager
	scManager := GetSmartChargingManager(client, solarClient, weatherClient)
	scManager.Start()
	defer scManager.Stop()

	// Initialize Telegram Bot
	telegramBot := NewTelegramBot(scManager)
	scManager.SetTelegramBot(telegramBot)
	telegramBot.Start()
	defer telegramBot.Stop()

	// 1. Serve main landing page
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, IndexTemplate, map[string]interface{}{"RefreshInterval": RefreshInterval})
	})

	// 2. Serve live-updating status template (polled by HTMX)
	http.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		props, err := client.FetchProperties()
		if err != nil {
			log.Printf("Error fetching properties: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		data := mapPropertiesToData(props)
		populateSmartChargingFields(&data)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, StatusTemplate, data)
	})

	// 3. Handle Switch (Power) Toggle POST
	http.HandleFunc("/control/switch", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		valStr := r.URL.Query().Get("value")
		val, err := strconv.ParseBool(valStr)
		if err != nil {
			http.Error(w, "Invalid value parameter", http.StatusBadRequest)
			return
		}

		log.Printf("Control Action: Setting Switch to %v", val)
		if val {
			err = client.SendCommand("switch", true)
			if err != nil {
				log.Printf("Error setting switch: %v", err)
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			time.Sleep(500 * time.Millisecond)
			if err := client.SendShadowProperty("switch", true); err != nil {
				log.Printf("Warning: Shadow API switch failed: %v", err)
			}
		} else {
			if err := client.StopCharger(); err != nil {
				log.Printf("Warning: StopCharger failed: %v", err)
			}
			// Automatically switch back to Smart Mode if we stop charging manually
			scManager.ToggleMode(true)
		}

		// Fetch updated status and render back to HTMX target container
		props, err := client.FetchProperties()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		data := mapPropertiesToData(props)
		
		// Force state override to match the command we just successfully sent
		// to prevent Tuya cloud latency from flipping the button back in the UI.
		data.Switch = val
		if !val {
			data.Power = 0
			data.CurrentA = 0
			data.CurrentB = 0
			data.CurrentC = 0
			data.WorkState = "charger_free"
			data.WorkStateClass = ""
			data.SmartModeEnabled = true // Force smart mode enabled in response
		} else {
			data.WorkState = "charging"
			data.WorkStateClass = "charging"
		}

		populateSmartChargingFields(&data)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, StatusTemplate, data)
	})

	// 4. Handle Amperage (Set16A) Limit POST
	http.HandleFunc("/control/amperage", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// Parse POST form parameter 'value'
		err := r.ParseForm()
		if err != nil {
			http.Error(w, "Failed to parse form", http.StatusBadRequest)
			return
		}

		valStr := r.FormValue("value")
		val, err := strconv.Atoi(valStr)
		if err != nil {
			http.Error(w, "Invalid amperage limit value", http.StatusBadRequest)
			return
		}

		log.Printf("Control Action: Setting Amperage Limit (Set16A) to %d A", val)
		err = client.SendCommand("Set16A", val)
		if err != nil {
			log.Printf("Error setting amperage limit: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		// Fetch updated status and render back to HTMX target container
		props, err := client.FetchProperties()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		data := mapPropertiesToData(props)
		data.AmperageLimit = val // Override latency
		populateSmartChargingFields(&data)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, StatusTemplate, data)
	})

	// 5. Handle Delay Start (SetDelayTime) POST
	http.HandleFunc("/control/delay", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		err := r.ParseForm()
		if err != nil {
			http.Error(w, "Failed to parse form", http.StatusBadRequest)
			return
		}

		valStr := r.FormValue("value")
		val, err := strconv.Atoi(valStr)
		if err != nil {
			http.Error(w, "Invalid delay start value", http.StatusBadRequest)
			return
		}

		log.Printf("Control Action: Setting Delay Start (SetDelayTime) to %d hours", val)
		err = client.SendCommand("SetDelayTime", val)
		if err != nil {
			log.Printf("Error setting delay start: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		props, err := client.FetchProperties()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		data := mapPropertiesToData(props)
		data.DelayTime = val // Override latency
		populateSmartChargingFields(&data)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, StatusTemplate, data)
	})

	// 6. Handle Max Charge Duration (SetDefineTime) POST
	http.HandleFunc("/control/chargetime", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		err := r.ParseForm()
		if err != nil {
			http.Error(w, "Failed to parse form", http.StatusBadRequest)
			return
		}

		valStr := r.FormValue("value")
		val, err := strconv.Atoi(valStr)
		if err != nil {
			http.Error(w, "Invalid charge duration value", http.StatusBadRequest)
			return
		}

		log.Printf("Control Action: Setting Max Charge Duration (SetDefineTime) to %d hours", val)
		err = client.SendCommand("SetDefineTime", val)
		if err != nil {
			log.Printf("Error setting charge duration: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		props, err := client.FetchProperties()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		data := mapPropertiesToData(props)
		data.ChargeTime = val // Override latency
		populateSmartChargingFields(&data)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, StatusTemplate, data)
	})

	// 7. Handle RFID Card Toggle POST
	http.HandleFunc("/control/rfid", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		valStr := r.URL.Query().Get("value")
		val, err := strconv.ParseBool(valStr)
		if err != nil {
			http.Error(w, "Invalid RFID parameter", http.StatusBadRequest)
			return
		}

		log.Printf("Control Action: Setting RFID Card Requirement to %v", val)
		err = client.SendCommand("RFID", val)
		if err != nil {
			log.Printf("Error setting RFID toggle: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		props, err := client.FetchProperties()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		data := mapPropertiesToData(props)
		data.RFID = val // Override latency
		if val {
			data.RFIDLabel = "Card Swipe Required"
			data.RFIDActionValue = false
			data.RFIDClass = "active"
		} else {
			data.RFIDLabel = "Bypassed (Plug & Charge)"
			data.RFIDActionValue = true
			data.RFIDClass = "bypass"
		}
		populateSmartChargingFields(&data)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, StatusTemplate, data)
	})

	http.HandleFunc("/control/smart-mode", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		valStr := r.URL.Query().Get("value")
		val, err := strconv.ParseBool(valStr)
		if err != nil {
			http.Error(w, "Invalid value parameter", http.StatusBadRequest)
			return
		}

		log.Printf("Control Action: Setting Smart Charging Mode to %v", val)
		scManager.ToggleMode(val)

		// When switching to manual mode, immediately start charging
		if !val {
			log.Printf("Manual Mode activated — starting charge with card swipe")
			// Step 1: Turn on charger with charge_now mode at max amps
			err := client.SendMultipleCommands(map[string]interface{}{
				"switch":    true,
				"work_mode": "charge_now",
				"Set16A":    16,
			})
			if err != nil {
				log.Printf("Error starting manual charge: %v", err)
			} else {
				// Step 2: Virtual card swipe via Shadow API
				time.Sleep(500 * time.Millisecond)
				if err := client.SendShadowProperty("RFID", false); err != nil {
					log.Printf("Error sending virtual card swipe: %v", err)
				} else {
					log.Printf("Manual mode: charger started + card swipe sent")
				}
			}
		} else {
			log.Printf("Smart Mode activated — stopping charger immediately")
			if err := client.StopCharger(); err != nil {
				log.Printf("Warning: StopCharger failed: %v", err)
			}
		}

		props, err := client.FetchProperties()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		data := mapPropertiesToData(props)

		// Force state override when switching to Smart Mode to prevent Tuya
		// cloud latency from showing the charger as still active.
		if val {
			data.Switch = false
			data.Power = 0
			data.CurrentA = 0
			data.CurrentB = 0
			data.CurrentC = 0
			data.WorkState = "charger_free"
			data.WorkStateClass = ""
		}

		populateSmartChargingFields(&data)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, StatusTemplate, data)
	})

	// --- Telegram Settings Page ---
	http.HandleFunc("/settings/telegram", func(w http.ResponseWriter, r *http.Request) {
		config := telegramBot.GetConfig()
		tData := TelegramSettingsData{
			BotToken:    config.BotToken,
			BotName:     telegramBot.GetBotName(),
			ChatEntries: config.ChatIDs,
			IsConnected: telegramBot.GetBotName() != "",
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = ParseAndRender(w, TelegramSettingsTemplate, tData)
	})

	http.HandleFunc("/settings/telegram/save-token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		_ = r.ParseForm()
		token := strings.TrimSpace(r.FormValue("bot_token"))
		if token == "" {
			http.Error(w, "Token cannot be empty", http.StatusBadRequest)
			return
		}

		if err := telegramBot.UpdateToken(token); err != nil {
			log.Printf("Error updating Telegram token: %v", err)
			http.Error(w, fmt.Sprintf("Failed to connect: %v", err), http.StatusInternalServerError)
			return
		}

		// Restart the bot with the new token
		telegramBot.Restart()

		// Redirect back to settings page
		http.Redirect(w, r, "/settings/telegram", http.StatusSeeOther)
	})

	http.HandleFunc("/settings/telegram/add-chat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		_ = r.ParseForm()
		chatIDStr := strings.TrimSpace(r.FormValue("chat_id"))
		name := strings.TrimSpace(r.FormValue("name"))

		chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
		if err != nil {
			http.Error(w, "Invalid Chat ID", http.StatusBadRequest)
			return
		}
		if name == "" {
			name = fmt.Sprintf("User %d", chatID)
		}

		if err := telegramBot.AddChatID(chatID, name); err != nil {
			log.Printf("Error adding chat ID: %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		http.Redirect(w, r, "/settings/telegram", http.StatusSeeOther)
	})

	http.HandleFunc("/settings/telegram/remove-chat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		chatIDStr := r.URL.Query().Get("id")
		chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
		if err != nil {
			http.Error(w, "Invalid Chat ID", http.StatusBadRequest)
			return
		}

		if err := telegramBot.RemoveChatID(chatID); err != nil {
			log.Printf("Error removing chat ID: %v", err)
		}

		http.Redirect(w, r, "/settings/telegram", http.StatusSeeOther)
	})

	http.HandleFunc("/settings/telegram/test", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		chatIDStr := r.URL.Query().Get("id")
		chatID, err := strconv.ParseInt(chatIDStr, 10, 64)
		if err != nil {
			http.Error(w, "Invalid Chat ID", http.StatusBadRequest)
			return
		}

		if err := telegramBot.SendTestMessage(chatID); err != nil {
			log.Printf("Error sending test message: %v", err)
			http.Error(w, fmt.Sprintf("Failed: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Test message sent!"))
	})

	// JSON endpoint to fetch 1-week history
	http.HandleFunc("/api/history", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if scManager == nil || scManager.historyManager == nil {
			_, _ = w.Write([]byte("[]"))
			return
		}
		entries := scManager.historyManager.GetEntries()
		out, err := json.Marshal(entries)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"error": %q}`, err.Error())))
			return
		}
		_, _ = w.Write(out)
	})

	// 8. Standalone JSON endpoint to check if the vehicle is connected
	http.HandleFunc("/api/vehicle-connected", func(w http.ResponseWriter, r *http.Request) {
		props, err := client.FetchProperties()
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"success": false, "error": %q}`, err.Error())))
			return
		}

		connected := false
		deviceState := "unknown"
		for _, prop := range props {
			if prop.Code == "DeviceState" {
				if val, ok := prop.Value.(string); ok {
					deviceState = val
					// "no_connet" is the Tuya firmware's typo for unplugged. 
					// Any other value (like "connet") indicates a connected vehicle.
					if val != "no_connet" && val != "no_connect" {
						connected = true
					}
				}
				break
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fmt.Sprintf(`{"success": true, "connected": %t, "raw_state": %q}`, connected, deviceState)))
	})

	// Debug: dump all raw device properties to find command codes
	http.HandleFunc("/api/debug/properties", func(w http.ResponseWriter, r *http.Request) {
		props, err := client.FetchProperties()
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"error": %q}`, err.Error())))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		out, _ := json.MarshalIndent(props, "", "  ")
		_, _ = w.Write(out)
	})

	// Debug: dump device specification (instruction set, valid enum values)
	http.HandleFunc("/api/debug/spec", func(w http.ResponseWriter, r *http.Request) {
		spec, err := client.FetchDeviceSpecification()
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(fmt.Sprintf(`{"error": %q}`, err.Error())))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		var parsed interface{}
		_ = json.Unmarshal(spec, &parsed)
		out, _ := json.MarshalIndent(parsed, "", "  ")
		_, _ = w.Write(out)
	})

	// Debug: send a test command to the device
	// Usage: /api/debug/send?code=RFID&value=false&type=bool
	http.HandleFunc("/api/debug/send", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		valueStr := r.URL.Query().Get("value")
		valueType := r.URL.Query().Get("type")
		if code == "" || valueStr == "" {
			http.Error(w, "Usage: ?code=RFID&value=false&type=bool", http.StatusBadRequest)
			return
		}
		var value interface{}
		switch valueType {
		case "bool":
			value = valueStr == "true"
		case "int":
			v, _ := strconv.Atoi(valueStr)
			value = v
		default:
			value = valueStr
		}
		log.Printf("[DEBUG] Sending shadow property: %s = %v (%s)", code, value, valueType)
		err := client.SendShadowProperty(code, value)
		if err != nil {
			log.Printf("[DEBUG] Command error: %v", err)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(fmt.Sprintf(`{"success": false, "error": %q}`, err.Error())))
			return
		}
		log.Printf("[DEBUG] Command sent OK: %s = %v", code, value)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fmt.Sprintf(`{"success": true, "code": %q, "value": %q}`, code, valueStr)))
	})

	// Start the web server
	port := "8080"
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}
	addr := ":" + port
	fmt.Printf("Server started on http://localhost%s\n", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}

func mapPropertiesToData(properties []Property) DashboardData {
	data := DashboardData{
		RefreshInterval:   RefreshInterval,
		OnlineState:       "offline",
		WorkState:         "Unknown",
		WorkStateClass:    "",
		WorkMode:          "Unknown",
		Switch:            false,
		VoltageA:          0,
		VoltageB:          0,
		VoltageC:          0,
		CurrentA:          0,
		CurrentB:          0,
		CurrentC:          0,
		PhaseFlag:         "Single phase",
		Power:             0,
		TotalEnergy:       0,
		SessionEnergy:     0,
		Temperature:       0,
		MaxAmperage:       "Unknown",
		AmperageLimit:     16,
		SwitchLabel:       "Start Charge",
		SwitchActionValue: true,
		SwitchClass:       "on",

		DelayTime:       0,
		ChargeTime:      0,
		RFID:            false,
		RFIDLabel:       "Bypassed (Plug & Charge)",
		RFIDActionValue: true,
		RFIDClass:       "bypass",
	}

	for _, prop := range properties {
		switch prop.Code {
		case "online_state":
			if val, ok := prop.Value.(string); ok {
				data.OnlineState = val
			}
		case "work_state":
			if val, ok := prop.Value.(string); ok {
				data.WorkState = val
				switch val {
				case "charging":
					data.WorkStateClass = "charging"
				case "charger_free":
					data.WorkStateClass = ""
				case "fault":
					data.WorkStateClass = "fault"
				}
			}
		case "work_mode":
			if val, ok := prop.Value.(string); ok {
				data.WorkMode = val
			}
		case "switch":
			if val, ok := prop.Value.(bool); ok {
				data.Switch = val
				if val {
					data.SwitchLabel = "Stop Charge"
					data.SwitchActionValue = false
					data.SwitchClass = "off"
				} else {
					data.SwitchLabel = "Start Charge"
					data.SwitchActionValue = true
					data.SwitchClass = "on"
				}
			}
		case "A_Voltage":
			if val, ok := prop.Value.(float64); ok {
				data.VoltageA = val
			}
		case "B_Voltage":
			if val, ok := prop.Value.(float64); ok {
				data.VoltageB = val
			}
		case "C_Voltage":
			if val, ok := prop.Value.(float64); ok {
				data.VoltageC = val
			}
		case "A_Current":
			if val, ok := prop.Value.(float64); ok {
				if val > 1000 {
					data.CurrentA = val / 1000.0
				} else {
					data.CurrentA = val / 10.0
				}
			}
		case "B_Current":
			if val, ok := prop.Value.(float64); ok {
				if val > 1000 {
					data.CurrentB = val / 1000.0
				} else {
					data.CurrentB = val / 10.0
				}
			}
		case "C_Current":
			if val, ok := prop.Value.(float64); ok {
				if val > 1000 {
					data.CurrentC = val / 1000.0
				} else {
					data.CurrentC = val / 10.0
				}
			}
		case "PhaseFlag":
			if val, ok := prop.Value.(string); ok {
				data.PhaseFlag = strings.Replace(val, "_", " ", -1)
			}
		case "DeviceState":
			if val, ok := prop.Value.(string); ok {
				data.VehicleState = val
				if val != "no_connet" && val != "no_connect" && val != "" {
					data.VehicleConnected = true
				}
			}
		case "DeviceKw":
			if val, ok := prop.Value.(float64); ok {
				if val > 1000 {
					data.Power = val / 1000.0
				} else {
					data.Power = val / 10.0
				}
			}
		case "DeviceKwh":
			if val, ok := prop.Value.(float64); ok {
				data.TotalEnergy = val
			}
		case "charge_energy_once":
			if val, ok := prop.Value.(float64); ok {
				data.SessionEnergy = val
			}
		case "DeviceTemp":
			if val, ok := prop.Value.(float64); ok {
				data.Temperature = val / 10.0
			}
		case "DeviceMaxSetA":
			if val, ok := prop.Value.(string); ok {
				data.MaxAmperage = val
			}
		case "Set16A":
			if val, ok := prop.Value.(float64); ok {
				data.AmperageLimit = int(val)
			}
		case "SetDelayTime":
			if val, ok := prop.Value.(float64); ok {
				data.DelayTime = int(val)
			}
		case "SetDefineTime":
			if val, ok := prop.Value.(float64); ok {
				data.ChargeTime = int(val)
			}
		case "RFID":
			if val, ok := prop.Value.(bool); ok {
				data.RFID = val
				if val {
					data.RFIDLabel = "Card Swipe Required"
					data.RFIDActionValue = false
					data.RFIDClass = "active"
				} else {
					data.RFIDLabel = "Bypassed (Plug & Charge)"
					data.RFIDActionValue = true
					data.RFIDClass = "bypass"
				}
			}
		}
	}

	// Adjust Switch state based on actual power draw or charging state
	isActuallyCharging := data.Power > 0.05
	isChargerEnabled := data.Switch || data.VehicleState == "charing" || data.VehicleState == "charging"

	if isActuallyCharging {
		// Power is actually flowing to the car
		data.Switch = true
		data.SwitchLabel = "Stop Charge"
		data.SwitchActionValue = false
		data.SwitchClass = "off"
		data.WorkState = "charging"
		data.WorkStateClass = "charging"
	} else if isChargerEnabled {
		// Switch is on but no power is flowing (car not accepting, charger idle)
		data.Switch = true
		data.SwitchLabel = "Stop Charge"
		data.SwitchActionValue = false
		data.SwitchClass = "off"
		data.WorkState = "enabled (idle)"
		data.WorkStateClass = ""
	} else {
		data.Switch = false
		data.SwitchLabel = "Start Charge"
		data.SwitchActionValue = true
		data.SwitchClass = "on"
	}

	return data
}

func populateSmartChargingFields(data *DashboardData) {
	if scManager == nil {
		return
	}
	status := scManager.GetStatus()
	data.SmartModeEnabled = status.Enabled
	data.SmartStatusMsg = status.StatusMessage
	data.SolarP_PV = status.P_PV / 1000.0
	data.SolarP_Grid = status.P_Grid / 1000.0
	data.SolarP_Load = math.Abs(status.P_Load) / 1000.0
	data.SolarSOC = status.SOC
	data.SolarP_Batt = status.P_Batt / 1000.0
	data.SolarTargetAmps = status.TargetAmps
	
	// Create a copy of logs in reverse order for nice terminal history layout
	reversedLogs := make([]string, len(status.Logs))
	for i, l := range status.Logs {
		reversedLogs[len(status.Logs)-1-i] = l
	}
	data.SolarLogs = reversedLogs

	if status.P_Grid < 0 {
		data.SolarGridClass = "export"
		data.SolarGridLabel = "Grid Export (Surplus)"
		data.SolarGridValue = math.Abs(status.P_Grid) / 1000.0
	} else {
		data.SolarGridClass = "import"
		data.SolarGridLabel = "Grid Import"
		data.SolarGridValue = status.P_Grid / 1000.0
	}

	// Forecasted charging start time
	if scManager.weatherClient != nil {
		numPhases := 1
		if data.PhaseFlag == "Three phase" || data.PhaseFlag == "Three_phase" || data.VoltageA > 300 {
			numPhases = 3
		}
		if envPhases := os.Getenv("NUM_PHASES"); envPhases != "" {
			if p, err := strconv.Atoi(envPhases); err == nil && (p == 1 || p == 3) {
				numPhases = p
			}
		}
		if numPhases == 3 {
			data.PhaseFlag = "Three phase"
		} else {
			data.PhaseFlag = "Single phase"
		}

		measuredV := 230.0
		if data.VoltageA > 0 {
			measuredV = data.VoltageA
		}

		var ampsToWatts float64
		if numPhases == 3 {
			if measuredV > 300 {
				ampsToWatts = math.Sqrt(3) * measuredV
			} else {
				ampsToWatts = 3.0 * measuredV
			}
		} else {
			ampsToWatts = measuredV
		}

		minWatts := 6.0 * ampsToWatts
		startThreshold := scManager.calculateStartThreshold(minWatts)

		nonCarLoad := math.Abs(status.P_Load)
		if status.CarPower > 0 {
			nonCarLoad = math.Max(0, nonCarLoad-status.CarPower)
		}

		forecast := scManager.weatherClient.ForecastChargingStart(
			status.P_PV,
			nonCarLoad,
			startThreshold,
		)
		if forecast == "Not expected today" {
			// Check next-day forecast
			_, label := scManager.weatherClient.NextSolarWindow(50)
			if label != "" {
				data.ForecastedStart = label
			} else {
				data.ForecastedStart = forecast
			}
		} else {
			data.ForecastedStart = forecast
		}
		data.SolarForecast = scManager.weatherClient.GetHourlyForecast(
			status.P_PV,
			nonCarLoad,
			startThreshold,
		)
	} else {
		data.ForecastedStart = "Weather data unavailable"
	}

	// Populate Telegram notification status
	if scManager.telegramBot != nil {
		tb := scManager.telegramBot
		data.TelegramConfigured = tb.IsConfigured()
		data.TelegramBotName = tb.GetBotName()
		data.TelegramChatCount = tb.GetChatCount()
		if tb.GetBotName() != "" {
			data.TelegramStatus = fmt.Sprintf("Connected as @%s (%d users)", tb.GetBotName(), tb.GetChatCount())
		} else if tb.GetConfig().BotToken != "" {
			data.TelegramStatus = "Token configured, connecting..."
		} else {
			data.TelegramStatus = "Not configured"
		}
	} else {
		data.TelegramStatus = "Not configured"
	}
}
