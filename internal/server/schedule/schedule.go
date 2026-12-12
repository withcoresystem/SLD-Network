// Package schedule computes recurring print times for the server scheduler.
package schedule

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	TypeDaily    = "daily"
	TypeWeekly   = "weekly"
	TypeInterval = "interval"
)

type Spec struct {
	Type            string `json:"scheduleType"`
	TimeOfDay       string `json:"timeOfDay"`
	Weekdays        []int  `json:"weekdays"`
	IntervalMinutes int    `json:"intervalMinutes"`
	Timezone        string `json:"timezone"`
}

func Normalize(spec Spec) (Spec, error) {
	spec.Type = strings.ToLower(strings.TrimSpace(spec.Type))
	spec.TimeOfDay = strings.TrimSpace(spec.TimeOfDay)
	spec.Timezone = strings.TrimSpace(spec.Timezone)
	switch spec.Type {
	case TypeDaily, TypeWeekly:
		parsed, err := time.Parse("15:04", spec.TimeOfDay)
		if err != nil {
			return spec, fmt.Errorf("time of day must be HH:MM")
		}
		spec.TimeOfDay = parsed.Format("15:04")
	case TypeInterval:
		if spec.IntervalMinutes < 5 || spec.IntervalMinutes > 7*24*60 {
			return spec, fmt.Errorf("interval must be between 5 and 10080 minutes")
		}
	default:
		return spec, fmt.Errorf("schedule type must be daily, weekly or interval")
	}
	if spec.Type == TypeWeekly {
		if len(spec.Weekdays) == 0 {
			return spec, fmt.Errorf("weekly schedule needs at least one weekday")
		}
		seen := map[int]bool{}
		out := make([]int, 0, len(spec.Weekdays))
		for _, day := range spec.Weekdays {
			if day < 0 || day > 6 {
				return spec, fmt.Errorf("weekday must be between 0 (Sunday) and 6 (Saturday)")
			}
			if seen[day] {
				continue
			}
			seen[day] = true
			out = append(out, day)
		}
		sort.Ints(out)
		spec.Weekdays = out
	} else {
		spec.Weekdays = nil
	}
	if spec.Timezone != "" {
		loc, err := time.LoadLocation(spec.Timezone)
		if err != nil {
			return spec, fmt.Errorf("unknown timezone %q", spec.Timezone)
		}
		spec.Timezone = loc.String()
	}
	return spec, nil
}

func location(tz string) (*time.Location, error) {
	if tz == "" || tz == "Local" {
		return time.Local, nil
	}
	return time.LoadLocation(tz)
}

// Next returns the first occurrence strictly after the supplied instant.
func Next(after time.Time, spec Spec) (time.Time, error) {
	spec, err := Normalize(spec)
	if err != nil {
		return time.Time{}, err
	}
	loc, err := location(spec.Timezone)
	if err != nil {
		return time.Time{}, err
	}
	after = after.UTC()
	if spec.Type == TypeInterval {
		base := after.Truncate(time.Minute)
		return base.Add(time.Duration(spec.IntervalMinutes) * time.Minute).UTC(), nil
	}
	parsed, _ := time.Parse("15:04", spec.TimeOfDay)
	hour, minute := parsed.Hour(), parsed.Minute()
	localAfter := after.In(loc)
	startDay := time.Date(localAfter.Year(), localAfter.Month(), localAfter.Day(), 0, 0, 0, 0, loc)
	for offset := 0; offset <= 8; offset++ {
		day := startDay.AddDate(0, 0, offset)
		candidate := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, loc)
		if !candidate.After(localAfter) {
			continue
		}
		if spec.Type == TypeWeekly && !containsDay(spec.Weekdays, int(day.Weekday())) {
			continue
		}
		return candidate.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("could not compute next run")
}

func containsDay(days []int, day int) bool {
	for _, d := range days {
		if d == day {
			return true
		}
	}
	return false
}
