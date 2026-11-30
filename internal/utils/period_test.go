package utils

import (
	"testing"
	"time"
)

func TestPeriodRange(t *testing.T) {
	now := time.Date(2024, time.March, 13, 15, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		period, from, to string
	}{
		{period: "today", from: "2024-03-13", to: "2024-03-13"},
		{period: "yesterday", from: "2024-03-12", to: "2024-03-12"},
		{period: "last-7-days", from: "2024-03-07", to: "2024-03-13"},
		{period: "last-30-days", from: "2024-02-13", to: "2024-03-13"},
		{period: "this-week", from: "2024-03-11", to: "2024-03-13"},
		{period: "last-week", from: "2024-03-04", to: "2024-03-10"},
		{period: "this-month", from: "2024-03-01", to: "2024-03-13"},
		{period: "last-month", from: "2024-02-01", to: "2024-02-29"},
		{period: "3-months", from: "2024-01-01", to: "2024-03-13"},
		{period: "12-months", from: "2023-04-01", to: "2024-03-13"},
		{period: "this-year", from: "2024-01-01", to: "2024-03-13"},
		{period: "last-year", from: "2023-01-01", to: "2023-12-31"},
	} {
		t.Run(tc.period, func(t *testing.T) {
			from, to, err := PeriodRange(tc.period, now)
			if err != nil || from != tc.from || to != tc.to {
				t.Errorf("PeriodRange(%q) = %q, %q, %v; want %q, %q, nil", tc.period, from, to, err, tc.from, tc.to)
			}
		})
	}

	if _, _, err := PeriodRange("next-week", now); err == nil || err.Error() != "unsupported period: next-week" {
		t.Errorf("PeriodRange(next-week) = %v, want unsupported period error", err)
	}
}
