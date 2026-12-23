package automation

import (
	"testing"
	"time"
)

func TestNextRunDailyAt1230Lima(t *testing.T) {
	loc, err := time.LoadLocation("America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 23, 11, 0, 0, 0, loc)
	next, err := NextRun("30 12 * * *", "America/Lima", from)
	if err != nil {
		t.Fatal(err)
	}
	expected := time.Date(2026, 12, 23, 12, 30, 0, 0, loc).UTC()
	if !next.Equal(expected) {
		t.Fatalf("expected %s, got %s", expected, next)
	}
	// After the scheduled minute, it must roll to the next day.
	after, err := NextRun("30 12 * * *", "America/Lima", expected.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !after.Equal(expected.Add(24 * time.Hour)) {
		t.Fatalf("expected next day, got %s", after)
	}
}

func TestNextRunWeeklyAndValidation(t *testing.T) {
	// 2026-12-23 is Wednesday; next Monday at 09:15.
	loc := time.UTC
	from := time.Date(2026, 12, 23, 10, 0, 0, 0, loc)
	next, err := NextRun("15 9 * * 1", "UTC", from)
	if err != nil {
		t.Fatal(err)
	}
	if next.Weekday() != time.Monday || next.Hour() != 9 || next.Minute() != 15 {
		t.Fatalf("unexpected weekly next run: %s", next)
	}
	if _, err := NextRun("bad", "UTC", from); err == nil {
		t.Fatal("invalid schedule must fail")
	}
	if _, err := NextRun("30 12 * * *", "Invalid/Zone", from); err == nil {
		t.Fatal("invalid timezone must fail")
	}
}
