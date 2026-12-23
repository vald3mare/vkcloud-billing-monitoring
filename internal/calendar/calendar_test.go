package calendar

import (
	"testing"
	"time"
)

func TestCalendar(t *testing.T) {
	cal, err := NewCalendar("Europe/Moscow", []string{"2026-12-21"}, []string{"2026-12-19"}, nil)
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
		{"2026-12-22T20:59:59Z", true},
	} {
		t.Run(tc.date, func(t *testing.T) {
			date, err := time.Parse(time.RFC3339, tc.date)
			if err != nil {
				t.Fatal(err)
			}
			if got := cal.IsWorkday(date); got != tc.want {
				t.Fatalf("got %t, want %t", got, tc.want)
			}
			if got := cal.IsWorkingTime(date); got != tc.want {
				t.Fatalf("calendar without work_hours: got %t, want %t", got, tc.want)
			}
		})
	}
}

func TestConflictingDates(t *testing.T) {
	if _, err := NewCalendar("UTC", []string{"2026-12-21"}, []string{"2026-12-21"}, nil); err == nil {
		t.Fatal("expected conflict error")
	}
}

func TestIsWorkingTime(t *testing.T) {
	cal, err := NewCalendar("Europe/Moscow", []string{"2026-12-21"}, []string{"2026-12-19"}, &WorkHours{Start: "07:30", End: "18:30"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, timestamp  string
		workday, working bool
	}{
		{"weekday 07:29", "2026-12-22T04:29:00Z", true, false},
		{"weekday 07:30", "2026-12-22T04:30:00Z", true, true},
		{"weekday 18:29", "2026-12-22T15:29:59Z", true, true},
		{"weekday 18:30", "2026-12-22T15:30:00Z", true, false},
		{"workday starts at local midnight", "2026-12-21T21:00:00Z", true, false},
		{"holiday 12:00", "2026-12-21T09:00:00Z", false, false},
		{"weekend 12:00", "2026-12-20T09:00:00Z", false, false},
		{"transferred workday 07:29", "2026-12-19T04:29:59Z", true, false},
		{"transferred workday 07:30", "2026-12-19T04:30:00Z", true, true},
		{"transferred workday 18:30", "2026-12-19T15:30:00Z", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.timestamp)
			if err != nil {
				t.Fatal(err)
			}
			if got := cal.IsWorkday(now); got != tc.workday {
				t.Errorf("IsWorkday = %t, want %t", got, tc.workday)
			}
			if got := cal.IsWorkingTime(now); got != tc.working {
				t.Errorf("IsWorkingTime = %t, want %t", got, tc.working)
			}
		})
	}
}

func TestWorkHoursValidation(t *testing.T) {
	for _, tc := range []struct {
		name, start, end string
		valid            bool
	}{
		{"normal", "07:30", "18:30", true},
		{"midnight start", "00:00", "23:59", true},
		{"missing start", "", "18:30", false},
		{"missing end", "07:30", "", false},
		{"short hour", "7:30", "18:30", false},
		{"short minute", "07:3", "18:30", false},
		{"seconds", "07:30:00", "18:30", false},
		{"space", " 07:30", "18:30", false},
		{"hour out of range", "07:30", "24:00", false},
		{"minute out of range", "07:30", "18:60", false},
		{"zero-length interval", "07:30", "07:30", false},
		{"overnight", "18:30", "07:30", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewCalendar("UTC", nil, nil, &WorkHours{Start: tc.start, End: tc.end})
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected validation result: %v", err)
			}
		})
	}
}
