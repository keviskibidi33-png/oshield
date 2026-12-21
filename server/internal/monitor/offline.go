package monitor

import (
	"context"
	"log/slog"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/db"
)

const (
	// DefaultOfflineThreshold marks a node offline when no heartbeat arrives within 90 seconds.
	DefaultOfflineThreshold = 90 * time.Second
	// DefaultCheckInterval sets how often the offline monitor scans registered nodes.
	DefaultCheckInterval = 30 * time.Second
)

// OfflineMonitor detects nodes whose heartbeat has stopped.
type OfflineMonitor struct {
	store     db.Store
	threshold time.Duration
	interval  time.Duration
	nowFn     func() time.Time
}

// NewOfflineMonitor creates an OfflineMonitor with default intervals.
func NewOfflineMonitor(store db.Store) *OfflineMonitor {
	return &OfflineMonitor{
		store:     store,
		threshold: DefaultOfflineThreshold,
		interval:  DefaultCheckInterval,
		nowFn:     time.Now,
	}
}

// Run starts the periodic node-liveness check until ctx is canceled.
func (m *OfflineMonitor) Run(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.CheckOnce(ctx)
		}
	}
}

// CheckOnce scans all nodes and opens a deduplicated node_offline incident for stale nodes.
func (m *OfflineMonitor) CheckOnce(ctx context.Context) {
	nodes, err := m.store.ListNodes()
	if err != nil {
		slog.Error("offline monitor failed to list nodes", "error", err)
		return
	}

	now := m.nowFn().UTC()
	for _, n := range nodes {
		if n.LastSeen.IsZero() {
			continue
		}
		if now.Sub(n.LastSeen) > m.threshold {
			fp := n.NodeID + ":node_offline:" + n.NodeID
			inc := db.Incident{
				ID:          "inc_offline_" + n.NodeID + "_" + now.Format("20060102150405"),
				NodeID:      n.NodeID,
				Fingerprint: fp,
				Kind:        "node_offline",
				Resource:    n.NodeID,
				LogLine:     "Node heartbeat missed for more than 90s",
				Service:     "system",
				Diagnosis:   "El nodo dejó de enviar heartbeat al servidor central.",
				Remediation: []string{"Verificar conectividad Tailscale y estado del servicio ozyagent."},
				Status:      "critical",
				Timestamp:   now,
			}
			if _, created, err := m.store.UpsertIncidentByFingerprint(ctx, inc); err == nil && created {
				slog.Warn("node marked offline", "node_id", n.NodeID)
			}
		}
	}
}
