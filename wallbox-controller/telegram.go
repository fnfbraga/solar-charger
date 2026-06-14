package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var telegramConfigFile = "telegram_config.json"

func init() {
	if dataDir := os.Getenv("DATA_DIR"); dataDir != "" {
		telegramConfigFile = filepath.Join(dataDir, "telegram_config.json")
	}
}

// TelegramConfig holds the persisted Telegram bot settings.
type TelegramConfig struct {
	BotToken string      `json:"bot_token"`
	ChatIDs  []ChatEntry `json:"chat_ids"`
}

// ChatEntry represents a single registered Telegram user/chat.
type ChatEntry struct {
	ChatID   int64  `json:"chat_id"`
	Name     string `json:"name"`
	AddedAt  string `json:"added_at"`
}

// TelegramBot manages the Telegram bot lifecycle, messaging, and callback handling.
type TelegramBot struct {
	mu        sync.RWMutex
	config    TelegramConfig
	bot       *tgbotapi.BotAPI
	scManager *SmartChargingManager
	stopChan  chan struct{}
	running   bool
	botName   string

	// Track sent message IDs per chat so we can edit them in-place
	activeMessages map[int64]int // chatID -> messageID
}

// NewTelegramBot creates a TelegramBot, loading config from the local JSON file.
func NewTelegramBot(scManager *SmartChargingManager) *TelegramBot {
	tb := &TelegramBot{
		scManager:      scManager,
		stopChan:       make(chan struct{}),
		activeMessages: make(map[int64]int),
	}
	tb.loadConfig()
	return tb
}

// IsConfigured returns true if the bot has a token and at least one chat ID.
func (tb *TelegramBot) IsConfigured() bool {
	tb.mu.RLock()
	defer tb.mu.RUnlock()
	return tb.config.BotToken != "" && len(tb.config.ChatIDs) > 0
}

// GetConfig returns a copy of the current config.
func (tb *TelegramBot) GetConfig() TelegramConfig {
	tb.mu.RLock()
	defer tb.mu.RUnlock()
	return tb.config
}

// GetBotName returns the bot's username if connected.
func (tb *TelegramBot) GetBotName() string {
	tb.mu.RLock()
	defer tb.mu.RUnlock()
	return tb.botName
}

// GetChatCount returns the number of registered chats.
func (tb *TelegramBot) GetChatCount() int {
	tb.mu.RLock()
	defer tb.mu.RUnlock()
	return len(tb.config.ChatIDs)
}

// UpdateToken sets a new bot token and reinitializes the bot connection.
func (tb *TelegramBot) UpdateToken(token string) error {
	tb.mu.Lock()
	tb.config.BotToken = token
	tb.mu.Unlock()

	if err := tb.saveConfig(); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	// Reinitialize bot connection
	return tb.initBot()
}

// AddChatID registers a new chat ID for notifications.
func (tb *TelegramBot) AddChatID(chatID int64, name string) error {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	// Check for duplicates
	for _, entry := range tb.config.ChatIDs {
		if entry.ChatID == chatID {
			return fmt.Errorf("chat ID %d already registered", chatID)
		}
	}

	tb.config.ChatIDs = append(tb.config.ChatIDs, ChatEntry{
		ChatID:  chatID,
		Name:    name,
		AddedAt: time.Now().Format("2006-01-02 15:04:05"),
	})

	return tb.saveConfigLocked()
}

// RemoveChatID removes a chat ID from the notification list.
func (tb *TelegramBot) RemoveChatID(chatID int64) error {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	filtered := make([]ChatEntry, 0, len(tb.config.ChatIDs))
	for _, entry := range tb.config.ChatIDs {
		if entry.ChatID != chatID {
			filtered = append(filtered, entry)
		}
	}
	tb.config.ChatIDs = filtered

	return tb.saveConfigLocked()
}

// Start initializes the bot API connection and begins polling for callbacks.
func (tb *TelegramBot) Start() {
	if err := tb.initBot(); err != nil {
		log.Printf("[TELEGRAM] Bot not started (will retry when configured): %v", err)
		return
	}

	tb.mu.Lock()
	if tb.running {
		tb.mu.Unlock()
		return
	}
	tb.running = true
	tb.mu.Unlock()

	go tb.pollUpdates()
}

// Stop shuts down the bot polling loop.
func (tb *TelegramBot) Stop() {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	if !tb.running {
		return
	}
	tb.running = false
	close(tb.stopChan)
}

// Restart stops and restarts the bot (e.g., after a token change).
func (tb *TelegramBot) Restart() {
	tb.mu.Lock()
	wasRunning := tb.running
	if wasRunning {
		tb.running = false
		close(tb.stopChan)
	}
	tb.stopChan = make(chan struct{})
	tb.mu.Unlock()

	// Give the old goroutine a moment to exit
	time.Sleep(500 * time.Millisecond)

	if err := tb.initBot(); err != nil {
		log.Printf("[TELEGRAM] Bot restart failed: %v", err)
		return
	}

	tb.mu.Lock()
	tb.running = true
	tb.mu.Unlock()

	go tb.pollUpdates()
	log.Println("[TELEGRAM] Bot restarted successfully")
}

// SendVehicleConnectedMessage sends an interactive notification to all registered chats.
func (tb *TelegramBot) SendVehicleConnectedMessage() {
	tb.mu.RLock()
	bot := tb.bot
	chatIDs := make([]ChatEntry, len(tb.config.ChatIDs))
	copy(chatIDs, tb.config.ChatIDs)
	tb.mu.RUnlock()

	if bot == nil || len(chatIDs) == 0 {
		log.Println("[TELEGRAM] Cannot send notification: bot not configured or no chat IDs")
		return
	}

	smartEnabled := true
	if tb.scManager != nil {
		smartEnabled = tb.scManager.GetStatus().Enabled
	}

	text, keyboard := tb.buildModeMessage(smartEnabled)

	for _, entry := range chatIDs {
		msg := tgbotapi.NewMessage(entry.ChatID, text)
		msg.ParseMode = "HTML"
		msg.ReplyMarkup = keyboard

		sent, err := bot.Send(msg)
		if err != nil {
			log.Printf("[TELEGRAM] Error sending to %s (%d): %v", entry.Name, entry.ChatID, err)
			continue
		}

		// Track the message ID so we can edit it in-place later
		tb.mu.Lock()
		tb.activeMessages[entry.ChatID] = sent.MessageID
		tb.mu.Unlock()

		log.Printf("[TELEGRAM] Notification sent to %s (%d), msgID=%d", entry.Name, entry.ChatID, sent.MessageID)
	}
}

// SendTestMessage sends a test message to verify the bot is working.
func (tb *TelegramBot) SendTestMessage(chatID int64) error {
	tb.mu.RLock()
	bot := tb.bot
	tb.mu.RUnlock()

	if bot == nil {
		return fmt.Errorf("bot is not connected")
	}

	text := "✅ <b>Wallbox Controller — Test Message</b>\n\n" +
		"Your Telegram notifications are configured correctly!\n" +
		"You'll receive alerts when a vehicle connects to the charger."

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "HTML"
	_, err := bot.Send(msg)
	return err
}

// buildModeMessage creates the message text and inline keyboard for the current mode.
func (tb *TelegramBot) buildModeMessage(smartEnabled bool) (string, tgbotapi.InlineKeyboardMarkup) {
	var text string
	if smartEnabled {
		text = "🔌 <b>Vehicle Connected to Charger</b>\n\n" +
			"⚡ <b>Smart Charging</b> is active — optimizing from solar surplus.\n\n" +
			"Tap below to switch charging mode:"
	} else {
		text = "🔌 <b>Vehicle Connected to Charger</b>\n\n" +
			"🔧 <b>Manual Mode</b> is active — charging from grid.\n\n" +
			"Tap below to switch charging mode:"
	}

	var smartLabel, manualLabel string
	if smartEnabled {
		smartLabel = "⚡ Smart Charge ✓"
		manualLabel = "🔧 Manual Mode"
	} else {
		smartLabel = "⚡ Smart Charge"
		manualLabel = "🔧 Manual Mode ✓"
	}

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(smartLabel, "smart"),
			tgbotapi.NewInlineKeyboardButtonData(manualLabel, "manual"),
		),
	)

	return text, keyboard
}

// initBot creates the Telegram bot API client from the stored token.
func (tb *TelegramBot) initBot() error {
	tb.mu.RLock()
	token := tb.config.BotToken
	tb.mu.RUnlock()

	if token == "" {
		return fmt.Errorf("no bot token configured")
	}

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return fmt.Errorf("failed to connect to Telegram: %w", err)
	}

	tb.mu.Lock()
	tb.bot = bot
	tb.botName = bot.Self.UserName
	tb.mu.Unlock()

	log.Printf("[TELEGRAM] Bot connected as @%s", bot.Self.UserName)
	return nil
}

// pollUpdates listens for button callback events from Telegram.
func (tb *TelegramBot) pollUpdates() {
	log.Println("[TELEGRAM] Starting update polling loop")

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30

	tb.mu.RLock()
	bot := tb.bot
	tb.mu.RUnlock()

	if bot == nil {
		log.Println("[TELEGRAM] Bot is nil, cannot poll updates")
		return
	}

	updates := bot.GetUpdatesChan(u)

	for {
		select {
		case <-tb.stopChan:
			log.Println("[TELEGRAM] Polling loop stopped")
			bot.StopReceivingUpdates()
			return
		case update := <-updates:
			if update.CallbackQuery != nil {
				tb.handleCallback(update.CallbackQuery)
			}
			// Handle /start command so users can self-register
			if update.Message != nil && update.Message.IsCommand() {
				tb.handleCommand(update.Message)
			}
		}
	}
}

// handleCallback processes inline keyboard button presses.
func (tb *TelegramBot) handleCallback(query *tgbotapi.CallbackQuery) {
	chatID := query.Message.Chat.ID
	messageID := query.Message.MessageID
	data := query.Data

	log.Printf("[TELEGRAM] Button callback from %s (chatID=%d): %s", query.From.FirstName, chatID, data)

	var smartEnabled bool
	switch data {
	case "smart":
		smartEnabled = true
		if tb.scManager != nil {
			tb.scManager.ToggleMode(true)
			// Stop charging immediately (asynchronously to avoid blocking the callback)
			go func() {
				log.Printf("[TELEGRAM] Smart Mode activated — stopping charger immediately")
				if err := tb.scManager.tuyaClient.StopCharger(); err != nil {
					log.Printf("[TELEGRAM] Error stopping charger: %v", err)
				}
			}()
		}
	case "manual":
		smartEnabled = false
		if tb.scManager != nil {
			tb.scManager.ToggleMode(false)
			// Start manual charging immediately (asynchronously to avoid blocking the callback)
			go func() {
				log.Printf("[TELEGRAM] Manual Mode activated — starting charge with card swipe")
				err := tb.scManager.tuyaClient.SendMultipleCommands(map[string]interface{}{
					"switch":    true,
					"work_mode": "charge_now",
					"Set16A":    16,
				})
				if err != nil {
					log.Printf("[TELEGRAM] Error starting manual charge: %v", err)
				} else {
					time.Sleep(500 * time.Millisecond)
					if err := tb.scManager.tuyaClient.SendShadowProperty("RFID", false); err != nil {
						log.Printf("[TELEGRAM] Error sending virtual card swipe: %v", err)
					} else {
						log.Printf("[TELEGRAM] Manual mode: charger started + card swipe sent via Telegram callback")
					}
				}
			}()
		}
	default:
		log.Printf("[TELEGRAM] Unknown callback data: %s", data)
		return
	}

	// Acknowledge the callback (removes loading spinner on button)
	var ackText string
	if smartEnabled {
		ackText = "⚡ Smart Charge activated"
	} else {
		ackText = "🔧 Manual Mode activated"
	}

	callback := tgbotapi.NewCallback(query.ID, ackText)
	if _, err := tb.bot.Request(callback); err != nil {
		log.Printf("[TELEGRAM] Error acknowledging callback: %v", err)
	}

	// Edit the same message in-place with updated state and buttons
	text, keyboard := tb.buildModeMessage(smartEnabled)

	editMsg := tgbotapi.NewEditMessageTextAndMarkup(chatID, messageID, text, keyboard)
	editMsg.ParseMode = "HTML"

	if _, err := tb.bot.Request(editMsg); err != nil {
		log.Printf("[TELEGRAM] Error editing message (chatID=%d, msgID=%d): %v", chatID, messageID, err)
	} else {
		log.Printf("[TELEGRAM] Message updated in-place (chatID=%d, msgID=%d) → %s mode",
			chatID, messageID, data)
	}
}

// handleCommand processes bot commands (e.g., /start for self-registration).
func (tb *TelegramBot) handleCommand(msg *tgbotapi.Message) {
	switch msg.Command() {
	case "start":
		chatID := msg.Chat.ID
		name := strings.TrimSpace(msg.From.FirstName + " " + msg.From.LastName)
		if name == "" {
			name = msg.From.UserName
		}

		// Auto-register the user
		err := tb.AddChatID(chatID, name)
		var replyText string
		if err != nil {
			if strings.Contains(err.Error(), "already registered") {
				replyText = fmt.Sprintf("👋 Welcome back, %s!\n\nYou're already registered for charger notifications.", name)
			} else {
				replyText = fmt.Sprintf("❌ Error registering: %v", err)
			}
		} else {
			replyText = fmt.Sprintf("✅ <b>Registered!</b>\n\n"+
				"Welcome, %s! You'll now receive notifications when a vehicle connects to the charger.\n\n"+
				"Your Chat ID: <code>%d</code>", name, chatID)
			log.Printf("[TELEGRAM] Auto-registered user %s (chatID=%d) via /start", name, chatID)
		}

		reply := tgbotapi.NewMessage(chatID, replyText)
		reply.ParseMode = "HTML"
		tb.bot.Send(reply)

	case "status":
		chatID := msg.Chat.ID
		var replyText string
		if tb.scManager != nil {
			status := tb.scManager.GetStatus()
			modeStr := "Smart Charge ⚡"
			if !status.Enabled {
				modeStr = "Manual Mode 🔧"
			}
			replyText = fmt.Sprintf("📊 <b>Charger Status</b>\n\n"+
				"Mode: %s\n"+
				"Status: %s\n"+
				"Solar PV: %.2f kW\n"+
				"Target Amps: %d A",
				modeStr, status.StatusMessage,
				status.P_PV/1000.0, status.TargetAmps)
		} else {
			replyText = "⚠ Smart charging manager not available"
		}

		reply := tgbotapi.NewMessage(chatID, replyText)
		reply.ParseMode = "HTML"
		tb.bot.Send(reply)
	}
}

// --- Config Persistence ---

func (tb *TelegramBot) loadConfig() {
	data, err := os.ReadFile(telegramConfigFile)
	if err != nil {
		if os.IsNotExist(err) {
			log.Println("[TELEGRAM] No config file found, starting with empty config")
			// Check .env fallback for initial migration
			tb.loadFromEnvFallback()
		} else {
			log.Printf("[TELEGRAM] Error reading config file: %v", err)
		}
	} else {
		if err := json.Unmarshal(data, &tb.config); err != nil {
			log.Printf("[TELEGRAM] Error parsing config file: %v", err)
		}
	}

	// Environment variable overrides configuration file
	if token := os.Getenv("TELEGRAM_BOT_TOKEN"); token != "" {
		tb.mu.Lock()
		tb.config.BotToken = token
		tb.mu.Unlock()
	}

	log.Printf("[TELEGRAM] Config loaded: token=%s..., %d chat(s)",
		maskToken(tb.config.BotToken), len(tb.config.ChatIDs))
}

// loadFromEnvFallback reads TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_IDS from .env for initial migration.
func (tb *TelegramBot) loadFromEnvFallback() {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	chatIDsStr := os.Getenv("TELEGRAM_CHAT_IDS")

	if token == "" {
		return
	}

	tb.config.BotToken = token

	if chatIDsStr != "" {
		for _, idStr := range strings.Split(chatIDsStr, ",") {
			idStr = strings.TrimSpace(idStr)
			chatID, err := strconv.ParseInt(idStr, 10, 64)
			if err != nil {
				log.Printf("[TELEGRAM] Invalid chat ID in env: %s", idStr)
				continue
			}
			tb.config.ChatIDs = append(tb.config.ChatIDs, ChatEntry{
				ChatID:  chatID,
				Name:    "Imported from .env",
				AddedAt: time.Now().Format("2006-01-02 15:04:05"),
			})
		}
	}

	// Persist the imported config to the JSON file
	if err := tb.saveConfig(); err != nil {
		log.Printf("[TELEGRAM] Error saving migrated config: %v", err)
	} else {
		log.Println("[TELEGRAM] Config migrated from .env to telegram_config.json")
	}
}

func (tb *TelegramBot) saveConfig() error {
	tb.mu.RLock()
	defer tb.mu.RUnlock()
	return tb.saveConfigLocked()
}

// saveConfigLocked saves config — caller must hold tb.mu lock.
func (tb *TelegramBot) saveConfigLocked() error {
	data, err := json.MarshalIndent(tb.config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	if err := os.WriteFile(telegramConfigFile, data, 0600); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}
	return nil
}

// maskToken returns a masked version of the token for logging.
func maskToken(token string) string {
	if len(token) <= 8 {
		return "***"
	}
	return token[:4] + "..." + token[len(token)-4:]
}
