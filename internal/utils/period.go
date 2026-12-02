package utils

import (
	"fmt"
	"strings"
	"time"
)

var periods = []string{"today", "yesterday", "last-7-days", "last-30-days", "this-week", "last-week", "this-month", "last-month", "3-months", "12-months", "this-year", "last-year"}

// PeriodHelp describes the supported UTC periods.
var PeriodHelp = "UTC period: " + strings.Join(periods[:len(periods)-1], ", ") + ", or " + periods[len(periods)-1] + " (3-months and 12-months include the current month through today)"

// PeriodRange returns inclusive UTC dates for period relative to now.
func PeriodRange(period string, now time.Time) (string, string, error) {
	now = now.UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	firstOfMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))

	var from, to time.Time
	switch period {
	case "today":
		from, to = today, today
	case "yesterday":
		from = today.AddDate(0, 0, -1)
		to = from
	case "last-7-days":
		from, to = today.AddDate(0, 0, -6), today
	case "last-30-days":
		from, to = today.AddDate(0, 0, -29), today
	case "this-week":
		from, to = monday, today
	case "last-week":
		from, to = monday.AddDate(0, 0, -7), monday.AddDate(0, 0, -1)
	case "this-month":
		from, to = firstOfMonth, today
	case "last-month":
		from, to = firstOfMonth.AddDate(0, -1, 0), firstOfMonth.AddDate(0, 0, -1)
	case "3-months":
		from, to = firstOfMonth.AddDate(0, -2, 0), today
	case "12-months":
		from, to = firstOfMonth.AddDate(0, -11, 0), today
	case "this-year":
		from, to = time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC), today
	case "last-year":
		from = time.Date(today.Year()-1, time.January, 1, 0, 0, 0, 0, time.UTC)
		to = time.Date(today.Year()-1, time.December, 31, 0, 0, 0, 0, time.UTC)
	default:
		return "", "", fmt.Errorf("unsupported period: %s (valid periods: %s)", period, strings.Join(periods, ", "))
	}
	return from.Format(time.DateOnly), to.Format(time.DateOnly), nil
}
