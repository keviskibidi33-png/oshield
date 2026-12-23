package automation

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// NextRun returns the next UTC time matching a 5-field cron schedule in the given timezone.
func NextRun(schedule, timezone string, from time.Time) (time.Time, error) {
	fields := strings.Fields(strings.TrimSpace(schedule))
	if len(fields) != 5 {
		return time.Time{}, fmt.Errorf("schedule must have 5 cron fields")
	}
	minutes, err := parseCronField(fields[0], 0, 59)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid minute: %w", err)
	}
	hours, err := parseCronField(fields[1], 0, 23)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid hour: %w", err)
	}
	doms, err := parseCronField(fields[2], 1, 31)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid day of month: %w", err)
	}
	months, err := parseCronField(fields[3], 1, 12)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid month: %w", err)
	}
	dows, err := parseCronField(fields[4], 0, 7)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid day of week: %w", err)
	}
	if dows[7] {
		dows[0] = true
	}
	loc := time.UTC
	if tz := strings.TrimSpace(timezone); tz != "" {
		loaded, err := time.LoadLocation(tz)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid timezone: %w", err)
		}
		loc = loaded
	}
	local := from.In(loc)
	domWildcard := fields[2] == "*"
	dowWildcard := fields[4] == "*"
	base := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	for day := 0; day < 3700; day++ {
		date := base.AddDate(0, 0, day)
		if !months[int(date.Month())] {
			continue
		}
		domMatch := doms[date.Day()]
		dowMatch := dows[int(date.Weekday())]
		dayOK := false
		switch {
		case domWildcard && dowWildcard:
			dayOK = true
		case domWildcard:
			dayOK = dowMatch
		case dowWildcard:
			dayOK = domMatch
		default:
			dayOK = domMatch || dowMatch
		}
		if !dayOK {
			continue
		}
		for hour := 0; hour < 24; hour++ {
			if !hours[hour] {
				continue
			}
			for minute := 0; minute < 60; minute++ {
				if !minutes[minute] {
					continue
				}
				candidate := time.Date(date.Year(), date.Month(), date.Day(), hour, minute, 0, 0, loc)
				if !candidate.Before(from) {
					return candidate.UTC(), nil
				}
			}
		}
	}
	return time.Time{}, fmt.Errorf("no next run found within range")
}

func parseCronField(field string, min, max int) (map[int]bool, error) {
	out := make(map[int]bool)
	parts := strings.Split(strings.TrimSpace(field), ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty field")
		}
		step := 1
		if strings.Contains(part, "/") {
			pieces := strings.SplitN(part, "/", 2)
			part = pieces[0]
			n, err := strconv.Atoi(pieces[1])
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("invalid step")
			}
			step = n
		}
		start, end := min, max
		if part != "*" {
			if strings.Contains(part, "-") {
				pieces := strings.SplitN(part, "-", 2)
				a, err1 := strconv.Atoi(pieces[0])
				b, err2 := strconv.Atoi(pieces[1])
				if err1 != nil || err2 != nil {
					return nil, fmt.Errorf("invalid range")
				}
				start, end = a, b
			} else {
				v, err := strconv.Atoi(part)
				if err != nil {
					return nil, fmt.Errorf("invalid value")
				}
				start, end = v, v
			}
		}
		if start < min || end > max || start > end {
			return nil, fmt.Errorf("value out of range")
		}
		for v := start; v <= end; v += step {
			out[v] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no values")
	}
	return out, nil
}
