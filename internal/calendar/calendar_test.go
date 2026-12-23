package calendar

import (
	"testing"
	"time"
)

func TestCalendar(t *testing.T) {
	cal, err := NewCalendar("Europe/Moscow", []string{"2026-12-21"}, []string{"2026-12-19"}, nil, nil)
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
	if _, err := NewCalendar("UTC", []string{"2026-12-21"}, []string{"2026-12-21"}, nil, nil); err == nil {
		t.Fatal("expected conflict error")
	}
}

func TestIsWorkingTime(t *testing.T) {
	cal, err := NewCalendar("Europe/Moscow", []string{"2026-12-21"}, []string{"2026-12-19"}, &WorkHours{Start: "07:30", End: "18:30"}, nil)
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

func TestServerWorkHoursUseLocalWorkdays(t *testing.T) {
	cal, err := NewCalendar("Europe/Moscow", []string{"2026-12-21"}, []string{"2026-12-19"},
		&WorkHours{Start: "07:30", End: "18:30"}, map[string]WorkHours{"late": {Start: "10:00", End: "22:00"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		timestamp     string
		defaultHours  bool
		overrideHours bool
	}{
		{"2026-12-22T06:59:59Z", true, false},
		{"2026-12-22T07:00:00Z", true, true},
		{"2026-12-22T18:59:59Z", false, true},
		{"2026-12-22T19:00:00Z", false, false},
		{"2026-12-21T09:00:00Z", false, false},
		{"2026-12-20T09:00:00Z", false, false},
		{"2026-12-19T07:00:00Z", true, true},
	} {
		t.Run(tc.timestamp, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.timestamp)
			if err != nil {
				t.Fatal(err)
			}
			if got := cal.IsWorkingTimeFor("default", now); got != tc.defaultHours {
				t.Errorf("default work hours = %t, want %t", got, tc.defaultHours)
			}
			if got := cal.IsWorkingTimeFor("late", now); got != tc.overrideHours {
				t.Errorf("override work hours = %t, want %t", got, tc.overrideHours)
			}
		})
	}
}

func TestServerWorkHoursWithoutGlobalInterval(t *testing.T) {
	cal, err := NewCalendar("UTC", nil, nil, nil, map[string]WorkHours{"early": {Start: "07:30", End: "11:30"}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 22, 23, 0, 0, 0, time.UTC)
	if !cal.IsWorkingTimeFor("default", now) || cal.IsWorkingTimeFor("early", now) {
		t.Fatal("expected a full workday for the default and a closed interval for the override")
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
			hours := WorkHours{Start: tc.start, End: tc.end}
			_, err := NewCalendar("UTC", nil, nil, &hours, nil)
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected validation result: %v", err)
			}
			_, err = NewCalendar("UTC", nil, nil, nil, map[string]WorkHours{"vm": hours})
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected override validation result: %v", err)
			}
		})
	}
}
