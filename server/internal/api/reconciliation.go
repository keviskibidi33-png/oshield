package api

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-shared/logsig"
)

// reconcileNodeIncidents closes or annuls open incidents whose healthy state is
// confirmed by the fresh heartbeat telemetry, and annuls legacy log noise.
func (api *ServerAPI) reconcileNodeIncidents(ctx context.Context, nodeID string, tel db.NodeTelemetry) {
	incidents, err := api.Store.ListIncidents()
	if err != nil {
		slog.Warn("incident reconciliation failed to list incidents", "node_id", nodeID, "error", err)
		return
	}
	for _, inc := range incidents {
		if inc.NodeID != nodeID || db.IsIncidentClosed(inc.Status) {
			continue
		}
		status, reason := reconcileIncidentStatus(inc, tel)
		if status == "" {
			continue
		}
		if _, err := api.Store.UpdateIncident(inc.ID, status); err != nil {
			slog.Warn("incident reconciliation update failed", "incident_id", inc.ID, "error", err)
			continue
		}
		slog.Info("incident auto-reconciled", "incident_id", inc.ID, "node_id", nodeID, "kind", inc.Kind, "status", status, "reason", reason)
		_ = api.Store.AppendAudit(ctx, db.AuditEntry{
			ActorType:  "system",
			ActorID:    "reconciler",
			Event:      "incident.auto_" + status,
			TargetType: "incident",
			TargetID:   inc.ID,
			Details: map[string]string{
				"node_id":  nodeID,
				"kind":     inc.Kind,
				"resource": inc.Resource,
				"reason":   reason,
			},
		})
	}
}

func reconcileIncidentStatus(inc db.Incident, tel db.NodeTelemetry) (string, string) {
	switch inc.Kind {
	case "node_offline":
		return "resolved", "heartbeat recibido"
	case "log":
		if !logsig.Actionable(inc.LogLine) {
			return "annulled", "log no accionable o ruido operativo conocido"
		}
	case "vm_down", "pve_probe_failed":
		if pveGuestRunning(tel.PVE, inc.Resource) {
			return "resolved", "telemetría PVE reporta la VM en ejecución"
		}
	case "docker_down":
		if dockerContainerHealthy(tel.Docker, inc.Resource, false) {
			return "resolved", "telemetría Docker reporta el contenedor en ejecución"
		}
	case "docker_unhealthy":
		if dockerContainerHealthy(tel.Docker, inc.Resource, true) {
			return "resolved", "telemetría Docker reporta el contenedor saludable"
		}
	case "docker_restart_loop":
		if dockerContainerHealthy(tel.Docker, inc.Resource, false) {
			return "resolved", "telemetría Docker reporta el contenedor estable en ejecución"
		}
	}
	return "", ""
}

func pveGuestRunning(pve *db.PVEStatusTelemetry, resource string) bool {
	if pve == nil {
		return false
	}
	resource = strings.TrimSpace(resource)
	for _, guest := range pve.Guests {
		if strconv.Itoa(guest.ID) == resource && strings.EqualFold(strings.TrimSpace(guest.Status), "running") {
			return true
		}
	}
	return false
}

func dockerContainerHealthy(docker *db.DockerStatusTelemetry, resource string, requireHealth bool) bool {
	if docker == nil {
		return false
	}
	resource = strings.TrimSpace(resource)
	for _, c := range docker.Containers {
		if strings.TrimSpace(c.Name) != resource {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(c.State), "running") {
			return false
		}
		if strings.EqualFold(strings.TrimSpace(c.Status), "restarting") {
			return false
		}
		if requireHealth && strings.EqualFold(strings.TrimSpace(c.Health), "unhealthy") {
			return false
		}
		return true
	}
	return false
}
