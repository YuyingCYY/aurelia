package worker

import (
	"testing"
	"time"
)

func TestUSMarketSchedule_AmericaNewYorkDSTTransitions(t *testing.T) {
	nyLoc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load America/New_York tzdata: %v", err)
	}

	// US market close sync runs at 17:30 America/New_York Mon-Fri ("30 17 * * 1-5").
	// Verify UTC wall-clock shifts cleanly between EST (UTC-5) and EDT (UTC-4) across 2026 DST boundaries:
	// - Spring Forward: Sunday 2026-03-08 02:00 EST -> 03:00 EDT
	// - Fall Back:      Sunday 2026-11-01 02:00 EDT -> 01:00 EST
	cases := []struct {
		name           string
		year           int
		month          time.Month
		day            int
		wantZone       string
		wantOffsetSecs int
		wantUTCHour    int
		wantUTCMinute  int
	}{
		{"Before Spring Forward (EST, UTC-5)", 2026, time.March, 6, "EST", -5 * 3600, 22, 30},
		{"After Spring Forward (EDT, UTC-4)", 2026, time.March, 9, "EDT", -4 * 3600, 21, 30},
		{"Before Fall Back (EDT, UTC-4)", 2026, time.October, 30, "EDT", -4 * 3600, 21, 30},
		{"After Fall Back (EST, UTC-5)", 2026, time.November, 2, "EST", -5 * 3600, 22, 30},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			triggerLocal := time.Date(tc.year, tc.month, tc.day, 17, 30, 0, 0, nyLoc)
			zone, offset := triggerLocal.Zone()
			if zone != tc.wantZone || offset != tc.wantOffsetSecs {
				t.Fatalf("zone=(%s, %d), want (%s, %d)", zone, offset, tc.wantZone, tc.wantOffsetSecs)
			}
			utc := triggerLocal.UTC()
			if utc.Hour() != tc.wantUTCHour || utc.Minute() != tc.wantUTCMinute {
				t.Fatalf("UTC trigger = %02d:%02d, want %02d:%02d", utc.Hour(), utc.Minute(), tc.wantUTCHour, tc.wantUTCMinute)
			}
		})
	}
}
