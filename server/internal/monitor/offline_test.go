package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/db"
)

func TestOfflineMonitorDetectsStaleNodesWithoutDuplicates(t *testing.T) {
	store := db.NewMemoryStore()
	_ = store.RegisterNode(db.Node{NodeID: "vm100", Name: "ubuntu-geofal"})

	m := NewOfflineMonitor(store)
	// Advance clock 2 minutes into the future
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
