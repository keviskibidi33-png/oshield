package watch

import (
	"fmt"
	"sync"
)

const (
	// DiskWarnPct triggers a warning alert at 85% usage.
	DiskWarnPct = 85.0
	// DiskCritPct triggers a critical alert at 95% usage.
	DiskCritPct = 95.0
	// DiskClearPct clears an active alert only after usage drops below 80% (hysteresis).
	DiskClearPct = 80.0
)

// DiskUsage holds total and used bytes for a filesystem mount point.
type DiskUsage struct {
	TotalBytes uint64
	FreeBytes  uint64
}

// StatFSFunc returns disk usage for a given path.
type StatFSFunc func(path string) (DiskUsage, error)

// DiskWatcher monitors mount points with hysteresis to avoid alert flapping.
type DiskWatcher struct {
	paths  []string
	statFn StatFSFunc
	mu     sync.Mutex
	active map[string]string // path -> "warning" | "critical"
}

// NewDiskWatcher creates a DiskWatcher for the provided mount points.
func NewDiskWatcher(paths []string) *DiskWatcher {
	return &DiskWatcher{
		paths:  paths,
		statFn: osStatFS,
		active: make(map[string]string),
	}
}

// CheckOnce inspects all configured mount points and returns disk anomalies.
func (w *DiskWatcher) CheckOnce() []Anomaly {
	var anomalies []Anomaly

	w.mu.Lock()
	defer w.mu.Unlock()

	for _, p := range w.paths {
		u, err := w.statFn(p)
		if err != nil || u.TotalBytes == 0 {
			continue
		}
		usedPct := float64(u.TotalBytes-u.FreeBytes) / float64(u.TotalBytes) * 100.0

		if usedPct >= DiskCritPct {
			w.active[p] = "critical"
			anomalies = append(anomalies, Anomaly{
				Kind:     "disk_critical",
				Resource: p,
				Severity: "critical",
				Service:  "system",
				Summary:  fmt.Sprintf("Mount %s disk usage critical: %.1f%%", p, usedPct),
			})
		} else if usedPct >= DiskWarnPct {
			if w.active[p] != "critical" {
				w.active[p] = "warning"
			}
			anomalies = append(anomalies, Anomaly{
				Kind:     "disk_warning",
				Resource: p,
				Severity: "warning",
				Service:  "system",
				Summary:  fmt.Sprintf("Mount %s disk usage high: %.1f%%", p, usedPct),
			})
		} else if usedPct < DiskClearPct {
			delete(w.active, p)
		} else if prev, ok := w.active[p]; ok {
			// Hysteresis band (80%..85%): keep reporting previous state until < 80%
			kind := "disk_warning"
			if prev == "critical" {
				kind = "disk_critical"
			}
			anomalies = append(anomalies, Anomaly{
				Kind:     kind,
				Resource: p,
				Severity: prev,
				Service:  "system",
				Summary:  fmt.Sprintf("Mount %s disk usage still above hysteresis threshold: %.1f%%", p, usedPct),
			})
		}
	}

	return anomalies
}
