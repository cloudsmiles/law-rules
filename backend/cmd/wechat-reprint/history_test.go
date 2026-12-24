package main

import (
	"testing"
	"time"
)

func TestHistoryWindow(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for day, want := range map[string]bool{"2025-12-23": false, "2025-12-24": true, "2026-12-24": true, "2026-12-25": false, "": false} {
		if withinYear(day, now) != want {
			t.Fatal(day)
		}
	}
}
