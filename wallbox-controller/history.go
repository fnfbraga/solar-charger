package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type HistoryEntry struct {
	Timestamp  time.Time `json:"timestamp"`
	P_PV       float64   `json:"p_pv"`        // Watts
	P_Load     float64   `json:"p_load"`      // Watts
	P_Batt     float64   `json:"p_batt"`      // Watts
	SOC        float64   `json:"soc"`         // %
	CarPower   float64   `json:"car_power"`   // Watts
	TargetAmps int       `json:"target_amps"` // Amps
	IsCharging bool      `json:"is_charging"`
}

type HistoryManager struct {
	mu         sync.RWMutex
	filePath   string
	entries    []HistoryEntry
	lastAppend time.Time
}

func NewHistoryManager() *HistoryManager {
	filePath := "history.json"
	if dataDir := os.Getenv("DATA_DIR"); dataDir != "" {
		filePath = filepath.Join(dataDir, "history.json")
		_ = os.MkdirAll(dataDir, 0755)
	}

	hm := &HistoryManager{
		filePath: filePath,
		entries:  []HistoryEntry{},
	}
	hm.load()
	return hm
}

func (hm *HistoryManager) load() {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	data, err := os.ReadFile(hm.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		log.Printf("[HISTORY] Error reading history file: %v", err)
		return
	}

	if err := json.Unmarshal(data, &hm.entries); err != nil {
		log.Printf("[HISTORY] Error parsing history JSON: %v", err)
		return
	}

	if len(hm.entries) > 0 {
		hm.lastAppend = hm.entries[len(hm.entries)-1].Timestamp
	}
	log.Printf("[HISTORY] Loaded %d history entries from %s", len(hm.entries), hm.filePath)
}

func (hm *HistoryManager) save() error {
	data, err := json.Marshal(hm.entries)
	if err != nil {
		return err
	}
	return os.WriteFile(hm.filePath, data, 0644)
}

func (hm *HistoryManager) AddEntry(pPV, pLoad, pBatt, soc, carPower float64, targetAmps int, isCharging bool) {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	now := time.Now()

	// Check if state changed significantly (e.g. charging state or current limit changed)
	isStateChanged := false
	if len(hm.entries) > 0 {
		prev := hm.entries[len(hm.entries)-1]
		if prev.IsCharging != isCharging || prev.TargetAmps != targetAmps {
			isStateChanged = true
		}
	}

	// Only append if at least 1 minute has elapsed, OR if a state change occurred
	if !hm.lastAppend.IsZero() && now.Sub(hm.lastAppend) < 1*time.Minute && !isStateChanged {
		return
	}

	entry := HistoryEntry{
		Timestamp:  now,
		P_PV:       pPV,
		P_Load:     pLoad,
		P_Batt:     pBatt,
		SOC:        soc,
		CarPower:   carPower,
		TargetAmps: targetAmps,
		IsCharging: isCharging,
	}

	hm.entries = append(hm.entries, entry)
	hm.lastAppend = now

	// Prune entries older than 7 days
	cutoff := now.Add(-7 * 24 * time.Hour)
	prunedCount := 0
	for i, e := range hm.entries {
		if e.Timestamp.After(cutoff) {
			if i > 0 {
				hm.entries = hm.entries[i:]
				prunedCount = i
			}
			break
		}
	}
	if len(hm.entries) > 0 && hm.entries[len(hm.entries)-1].Timestamp.Before(cutoff) {
		prunedCount = len(hm.entries)
		hm.entries = []HistoryEntry{}
	}

	if prunedCount > 0 {
		log.Printf("[HISTORY] Pruned %d history entries older than 1 week", prunedCount)
	}

	if err := hm.save(); err != nil {
		log.Printf("[HISTORY] Error saving history file: %v", err)
	}
}

func (hm *HistoryManager) GetEntries() []HistoryEntry {
	hm.mu.RLock()
	defer hm.mu.RUnlock()

	copied := make([]HistoryEntry, len(hm.entries))
	copy(copied, hm.entries)
	return copied
}
