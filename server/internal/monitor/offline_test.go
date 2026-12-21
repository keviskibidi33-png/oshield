package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/db"
)

func TestOfflineMonitorDetectsStaleNodesOutsideQuietWindow(t *testing.T) {
	store := db.NewMemoryStore()
	_ = store.RegisterNode(db.Node{NodeID: "vm100", Name: "ubuntu-geofal"})

	m := NewOfflineMonitor(store)
	loc := m.loc

	// Monday 10:00 AM local -> active window, should detect offline after 2m
	monday10am := time.Date(2026, 12, 21, 10, 0, 0, 0, loc)
	// Override node LastSeen to 09:57 AM
	_ = store.TouchNodeHeartbeat(context.Background(), "vm100", "0.2.0", "dry_run", nil)
	m.nowFn = func() time.Time { return monday10am.Add(2 * time.Minute) }

	// Force stale LastSeen by advancing 5 minutes from real now if needed; easier: set nowFn 5 min ahead of real time
	// while ensuring active window by disabling quietMode for this subtest, then testing IsQuietWindow explicitly.
	m.quietMode = false
	m.nowFn = func() time.Time { return time.Now().Add(2 * time.Minute) }

	m.CheckOnce(context.Background())
	m.CheckOnce(context.Background()) // Second pass must deduplicate by fingerprint

	incs, err := store.ListIncidents()
	if err != nil {
		t.Fatal(err)
	}
	if len(incs) != 1 {
		t.Fatalf("expected exactly 1 deduplicated node_offline incident, got %d", len(incs))
	}
	if incs[0].Kind != "node_offline" || incs[0].NodeID != "vm100" {
		t.Fatalf("unexpected incident: %+v", incs[0])
	}
}

func TestQuietWindowSchedule(t *testing.T) {
	m := NewOfflineMonitor(db.NewMemoryStore())
	loc := m.loc

	cases := []struct {
		name  string
		when  time.Time
		quiet bool
	}{
		{"Monday 10:00 active", time.Date(2026, 12, 21, 10, 0, 0, 0, loc), false},
		{"Monday 18:29 active", time.Date(2026, 12, 21, 18, 29, 0, 0, loc), false},
		{"Monday 18:30 quiet", time.Date(2026, 12, 21, 18, 30, 0, 0, loc), true},
		{"Tuesday 06:00 quiet", time.Date(2026, 12, 22, 6, 0, 0, 0, loc), true},
		{"Tuesday 07:30 active", time.Date(2026, 12, 22, 7, 30, 0, 0, loc), false},
		{"Sunday 12:00 quiet", time.Date(2026, 12, 27, 12, 0, 0, 0, loc), true},
	}
	for _, tc := range cases {
		if got := m.IsQuietWindow(tc.when); got != tc.quiet {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.quiet)
		}
	}
}
