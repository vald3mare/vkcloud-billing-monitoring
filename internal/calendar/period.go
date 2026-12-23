package calendar

import "time"

func MonthStart(local time.Time) time.Time {
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, local.Location())
}

func ClosedWeek(local time.Time) (start, end time.Time) {
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	daysSinceMonday := (int(today.Weekday()) + 6) % 7
	end = today.AddDate(0, 0, -daysSinceMonday)
	return end.AddDate(0, 0, -7), end
}
