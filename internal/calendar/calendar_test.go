package calendar

import (
	"testing"
	"time"
)

func TestCalendar(t *testing.T) {
	cal, err := NewCalendar("Europe/Moscow", []string{"2026-12-21"}, []string{"2026-12-19"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		date string
		want bool
	}{
		{"2026-12-19T10:00:00Z", true},
		{"2026-12-20T10:00:00Z", false},
		{"2026-12-20T21:00:00Z", false},
		{"2026-12-21T21:00:00Z", true},
	} {
		t.Run(tc.date, func(t *testing.T) {
			date, err := time.Parse(time.RFC3339, tc.date)
			if err != nil {
				t.Fatal(err)
			}
			if got := cal.IsWorkday(date); got != tc.want {
				t.Fatalf("got %t, want %t", got, tc.want)
			}
		})
	}
}

func TestConflictingDates(t *testing.T) {
	if _, err := NewCalendar("UTC", []string{"2026-12-21"}, []string{"2026-12-21"}); err == nil {
		t.Fatal("expected conflict error")
	}
}
