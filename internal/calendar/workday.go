package calendar

import (
	"fmt"
	"time"
)

const dateLayout = "2006-01-02"

func (c *calendar) IsWorkday(now time.Time) bool {
	return c.isWorkday(now.In(c.location))
}

func (c *calendar) isWorkday(local time.Time) bool {
	date := local.Format(dateLayout)
	if _, ok := c.workdays[date]; ok {
		return true
	}
	if _, ok := c.holidays[date]; ok {
		return false
	}
	return local.Weekday() != time.Saturday && local.Weekday() != time.Sunday
}

func dates(values []string) (map[string]struct{}, error) {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		if _, err := time.Parse(dateLayout, value); err != nil {
			return nil, fmt.Errorf("invalid date %q: %w", value, err)
		}
		result[value] = struct{}{}
	}
	return result, nil
}
