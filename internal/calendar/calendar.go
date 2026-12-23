package calendar

import (
	"fmt"
	"time"
)

type Calendar interface {
	IsWorkday(now time.Time) bool
	IsWorkingTime(now time.Time) bool
	IsWorkingTimeFor(serverID string, now time.Time) bool
}

type WorkHours struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type workInterval struct {
	start int
	end   int
}

type calendar struct {
	location  *time.Location
	holidays  map[string]struct{}
	workdays  map[string]struct{}
	hours     *workInterval
	overrides map[string]workInterval
}

func NewCalendar(timezone string, holidays, workdays []string, hours *WorkHours, serverHours map[string]WorkHours) (Calendar, error) {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, fmt.Errorf("load timezone: %w", err)
	}
	closed, err := dates(holidays)
	if err != nil {
		return nil, fmt.Errorf("holidays: %w", err)
	}
	opened, err := dates(workdays)
	if err != nil {
		return nil, fmt.Errorf("workdays: %w", err)
	}
	for date := range opened {
		if _, ok := closed[date]; ok {
			return nil, fmt.Errorf("date %s is both a holiday and a workday", date)
		}
	}
	interval, err := parseWorkHours(hours)
	if err != nil {
		return nil, fmt.Errorf("calendar.work_hours: %w", err)
	}
	overrides := make(map[string]workInterval, len(serverHours))
	for id, hours := range serverHours {
		override, err := parseWorkHours(&hours)
		if err != nil {
			return nil, fmt.Errorf("instances.work_hours[%q]: %w", id, err)
		}
		overrides[id] = *override
	}
	return &calendar{location: location, holidays: closed, workdays: opened, hours: interval, overrides: overrides}, nil
}
