package billing

import (
	"fmt"
	"time"
)

const (
	monthLayout = "2006-01"
	dayLayout   = "2006-01-02"
)

func ParseMonth(value string, location *time.Location) (time.Time, error) {
	month, err := time.ParseInLocation(monthLayout, value, location)
	if err != nil || month.Year() < 1 || month.Format(monthLayout) != value {
		return time.Time{}, fmt.Errorf("billing month %q must be YYYY-MM", value)
	}
	return month, nil
}

func monthStart(now time.Time, location *time.Location) time.Time {
	local := now.In(location)
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, location)
}

func periodFor(month, now time.Time) Period {
	last := month.AddDate(0, 1, -1)
	if now.Before(last) {
		last = now.In(month.Location())
	}
	return Period{DateFrom: month.Format(dayLayout), DateTo: last.Format(dayLayout), Timezone: month.Location().String()}
}
