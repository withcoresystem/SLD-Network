package schedule

import (
	"testing"
	"time"
)

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestNextDailyUTC(t *testing.T) {
	spec, err := Normalize(Spec{Type: TypeDaily, TimeOfDay: "8:30", Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	if spec.TimeOfDay != "08:30" {
		t.Fatalf("normalized time = %q", spec.TimeOfDay)
	}
	got, err := Next(mustTime(t, "2026-12-08T08:00:00Z"), spec)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-12-08T08:30:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("next = %s want %s", got, want)
	}
	got, err = Next(mustTime(t, "2026-12-08T09:00:00Z"), spec)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-12-09T08:30:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("next day = %s want %s", got, want)
	}
}

func TestNextWeeklyAndTimezone(t *testing.T) {
	spec, err := Normalize(Spec{
		Type: TypeWeekly, TimeOfDay: "08:00", Weekdays: []int{3, 3, 1},
		Timezone: "Asia/Ho_Chi_Minh",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Weekdays) != 2 || spec.Weekdays[0] != 1 || spec.Weekdays[1] != 3 {
		t.Fatalf("weekdays = %v", spec.Weekdays)
	}
	// 2026-12-08 is Tuesday. Wednesday 08:00 local (UTC+7) = 01:00Z.
	got, err := Next(mustTime(t, "2026-12-08T00:00:00Z"), spec)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-12-09T01:00:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("next = %s want %s", got, want)
	}
}

func TestNextIntervalAndValidation(t *testing.T) {
	spec, err := Normalize(Spec{Type: TypeInterval, IntervalMinutes: 15})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Next(mustTime(t, "2026-12-08T10:00:37Z"), spec)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-12-08T10:15:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("next = %s want %s", got, want)
	}
	for _, bad := range []Spec{
		{Type: TypeDaily, TimeOfDay: "25:00"},
		{Type: TypeWeekly, TimeOfDay: "08:00"},
		{Type: TypeInterval, IntervalMinutes: 1},
		{Type: "cron", TimeOfDay: "08:00"},
		{Type: TypeDaily, TimeOfDay: "08:00", Timezone: "Mars/Base"},
	} {
		if _, err := Normalize(bad); err == nil {
			t.Fatalf("expected validation error for %+v", bad)
		}
	}
}
