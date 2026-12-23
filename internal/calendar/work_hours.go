package calendar

import (
	"fmt"
	"time"
)

func (c *calendar) IsWorkingTime(now time.Time) bool {
	local := now.In(c.location)
	if !c.isWorkday(local) {
		return false
	}
	if c.hours == nil {
		return true
	}
	minute := local.Hour()*60 + local.Minute()
	return c.hours.start <= minute && minute < c.hours.end
}

func parseWorkHours(hours *WorkHours) (*workInterval, error) {
	if hours == nil {
		return nil, nil
	}
	start, err := parseClockTime(hours.Start)
	if err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}
	end, err := parseClockTime(hours.End)
	if err != nil {
		return nil, fmt.Errorf("end: %w", err)
	}
	if start >= end {
		return nil, fmt.Errorf("start must be before end")
	}
	return &workInterval{start: start, end: end}, nil
}

func parseClockTime(value string) (int, error) {
	const layout = "15:04"
	clock, err := time.Parse(layout, value)
	if err != nil || clock.Format(layout) != value {
		return 0, fmt.Errorf("invalid time %q, expected HH:MM", value)
	}
	return clock.Hour()*60 + clock.Minute(), nil
}
