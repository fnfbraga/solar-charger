package main

import (
	"fmt"
	"testing"
	"time"
)

func TestNextSolarWindowLogic(t *testing.T) {
	loc := time.FixedZone("Europe/Zurich", 7200)

	t1, _ := time.ParseInLocation("2006-01-02T15:04", "2026-06-12T19:00", loc)
	t2, _ := time.ParseInLocation("2006-01-02T15:04", "2026-06-12T20:00", loc)
	t3, _ := time.ParseInLocation("2006-01-02T15:04", "2026-06-13T08:00", loc)

	forecastEntries := []forecastEntry{
		{Time: t1, Radiation: 80, Clouds: 10},
		{Time: t2, Radiation: 60, Clouds: 10},
		{Time: t3, Radiation: 100, Clouds: 5},
	}

	// Mock current time: 2026-06-12 21:50:51 +0200 CEST
	now := time.Date(2026, 6, 12, 21, 50, 51, 0, loc)
	nowTruncated := now.Truncate(time.Hour)

	var foundTime time.Time
	var foundLabel string

	todayYear, todayMonth, todayDay := now.Date()

	for _, entry := range forecastEntries {
		if entry.Time.Before(nowTruncated) {
			continue
		}
		if entry.Radiation >= 50 {
			entryYear, entryMonth, entryDay := entry.Time.Date()
			if entryYear == todayYear && entryMonth == todayMonth && entryDay == todayDay {
				foundTime = entry.Time
				foundLabel = fmt.Sprintf("Today ~%02d:00", entry.Time.Hour())
				break
			}
			foundTime = entry.Time
			foundLabel = fmt.Sprintf("Tomorrow ~%02d:00", entry.Time.Hour())
			break
		}
	}

	// We expect t1 and t2 to be skipped because they are before nowTruncated (21:00 CEST).
	// We expect t3 to be found, which is Tomorrow ~08:00.
	if foundTime.IsZero() {
		t.Fatalf("Expected to find a solar window, but got none")
	}

	expectedTime := t3
	expectedLabel := "Tomorrow ~08:00"

	if !foundTime.Equal(expectedTime) {
		t.Errorf("Expected found time to be %v, got %v", expectedTime, foundTime)
	}
	if foundLabel != expectedLabel {
		t.Errorf("Expected found label to be %q, got %q", expectedLabel, foundLabel)
	}
}
