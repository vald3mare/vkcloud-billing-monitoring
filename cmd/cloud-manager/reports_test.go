package main

import (
	"testing"
	"time"
)

func TestParseClosedReportPeriod(t *testing.T) {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		value  string
		weekly bool
		end    string
	}{
		{"2026-12", false, "2027-01-01"},
		{"2026-12-21", true, "2026-12-28"},
		{"2026-12-22", true, ""},
		{"2026-12-28", true, ""},
		{"2027-01", false, ""},
		{"", true, ""},
	} {
		t.Run(test.value, func(t *testing.T) {
			start, end, err := parseReportPeriod(test.value, test.weekly, location, now)
			if test.end == "" {
				if err == nil {
					t.Fatal("invalid or open period accepted")
				}
				return
			}
			if err != nil || start.Location() != location || end.Format(time.DateOnly) != test.end {
				t.Fatalf("period = %s — %s, %v", start, end, err)
			}
		})
	}
}
