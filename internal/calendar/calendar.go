package calendar

import (
	"fmt"
	"time"
)

type Calendar interface {
	IsWorkday(now time.Time) bool
}

type calendar struct {
	location *time.Location
	holidays map[string]struct{}
	workdays map[string]struct{}
}

func NewCalendar(timezone string, holidays, workdays []string) (Calendar, error) {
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
	return &calendar{location: location, holidays: closed, workdays: opened}, nil
}
