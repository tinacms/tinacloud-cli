package utils

import (
	"os"
	"strings"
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

	if _, _, err := PeriodRange("next-week", now); err == nil || err.Error() != "unsupported period: next-week (valid periods: "+strings.Join(periods, ", ")+")" {
		t.Errorf("PeriodRange(next-week) = %v, want unsupported period error", err)
	}
}

func TestPeriodRangeBoundaries(t *testing.T) {
	sydney, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, period, from, to string
		now                    time.Time
	}{
		{name: "January last month", period: "last-month", now: time.Date(2025, 1, 15, 9, 0, 0, 0, time.UTC), from: "2024-12-01", to: "2024-12-31"},
		{name: "January three months", period: "3-months", now: time.Date(2025, 1, 15, 9, 0, 0, 0, time.UTC), from: "2024-11-01", to: "2025-01-15"},
		{name: "31st anchor", period: "3-months", now: time.Date(2024, 3, 31, 9, 0, 0, 0, time.UTC), from: "2024-01-01", to: "2024-03-31"},
		{name: "Sydney UTC date", period: "today", now: time.Date(2024, 3, 14, 0, 30, 0, 0, sydney), from: "2024-03-13", to: "2024-03-13"},
		{name: "Sunday", period: "this-week", now: time.Date(2024, 3, 17, 9, 0, 0, 0, time.UTC), from: "2024-03-11", to: "2024-03-17"},
		{name: "Monday", period: "this-week", now: time.Date(2024, 3, 11, 9, 0, 0, 0, time.UTC), from: "2024-03-11", to: "2024-03-11"},
		{name: "last week on Sunday", period: "last-week", now: time.Date(2024, 3, 17, 9, 0, 0, 0, time.UTC), from: "2024-03-04", to: "2024-03-10"},
		{name: "yesterday on January 1", period: "yesterday", now: time.Date(2025, 1, 1, 9, 0, 0, 0, time.UTC), from: "2024-12-31", to: "2024-12-31"},
		{name: "UTC date behind", period: "today", now: time.Date(2024, 3, 13, 22, 0, 0, 0, time.FixedZone("UTC-5", -5*60*60)), from: "2024-03-14", to: "2024-03-14"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from, to, err := PeriodRange(tc.period, tc.now)
			if err != nil || from != tc.from || to != tc.to {
				t.Errorf("PeriodRange(%q, %v) = %q, %q, %v; want %q, %q, nil", tc.period, tc.now, from, to, err, tc.from, tc.to)
			}
		})
	}
}

func TestPeriodManPages(t *testing.T) {
	for _, page := range []string{"activity", "org", "project"} {
		t.Run(page, func(t *testing.T) {
			data, err := os.ReadFile("../../man/tinacloud-" + page + ".1.ronn")
			if err != nil {
				t.Fatal(err)
			}
			for _, period := range periods {
				if !strings.Contains(string(data), "`"+period+"`") {
					t.Errorf("man page missing period %q", period)
				}
			}
		})
	}
}
