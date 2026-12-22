package monitor

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/db"
)

const (
	// DefaultOfflineThreshold marks a node offline when no heartbeat arrives within 90 seconds.
	DefaultOfflineThreshold = 90 * time.Second
	// DefaultCheckInterval sets how often the offline monitor scans registered nodes.
	DefaultCheckInterval = 30 * time.Second
)

// OfflineMonitor detects nodes whose heartbeat has stopped outside scheduled shutdown windows.
type OfflineMonitor struct {
	store     db.Store
	threshold time.Duration
	interval  time.Duration
	loc       *time.Location
	quietMode bool
	nowFn     func() time.Time
}

// NewOfflineMonitor creates an OfflineMonitor configured for America/Lima (or OZY_MAINTENANCE_TZ).
func NewOfflineMonitor(store db.Store) *OfflineMonitor {
	tzName := os.Getenv("OZY_MAINTENANCE_TZ")
	if tzName == "" {
		tzName = "America/Lima"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.FixedZone("PET", -5*3600)
	}
	quiet := os.Getenv("OZY_NIGHTLY_SHUTDOWN") != "false"
	return &OfflineMonitor{
		store:     store,
		threshold: DefaultOfflineThreshold,
		interval:  DefaultCheckInterval,
		loc:       loc,
		quietMode: quiet,
		nowFn:     time.Now,
	}
}

// IsQuietWindow reports whether t falls within the scheduled nightly shutdown (18:30-07:30) or Sunday.
func (m *OfflineMonitor) IsQuietWindow(t time.Time) bool {
	if !m.quietMode {
		return false
	}
	local := t.In(m.loc)
	if local.Weekday() == time.Sunday {
		return true
	}
	mins := local.Hour()*60 + local.Minute()
	return mins >= 18*60+30 || mins < 7*60+30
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
	now := m.nowFn().UTC()
	if m.IsQuietWindow(now) {
		return
	}

	nodes, err := m.store.ListNodes()
	if err != nil {
		slog.Error("offline monitor failed to list nodes", "error", err)
		return
	}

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
				Remediation: []string{"Node heartbeat missed for more than 90s"},
				Plan: []string{
					"Verificar que el nodo esté encendido y accesible desde su consola.",
					"Comprobar la conectividad Tailscale y la IP del tailnet.",
					"Revisar el estado del servicio ozyagent y sus logs.",
					"Confirmar que el heartbeat reaparece en OzyShield.",
				},
				ManualOnly: true,
				Status:     "critical",
				Timestamp:  now,
			}
			if _, created, err := m.store.UpsertIncidentByFingerprint(ctx, inc); err == nil && created {
				slog.Warn("node marked offline", "node_id", n.NodeID)
			}
		}
	}
}
