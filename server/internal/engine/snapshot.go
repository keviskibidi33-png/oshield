package engine

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-shared/catalog"
)

const maxSnapshotBytes = 32768

// SnapIncidentSummary holds a sanitized active incident summary for heuristic/LLM assistants.
type SnapIncidentSummary struct {
	ID             string            `json:"id"`
	NodeID         string            `json:"node_id"`
	Kind           string            `json:"kind"`
	Resource       string            `json:"resource"`
	Service        string            `json:"service"`
	Status         string            `json:"status"`
	Diagnosis      string            `json:"diagnosis,omitempty"`
	Remediation    []string          `json:"remediation,omitempty"`
	Plan           []string          `json:"plan,omitempty"`
	Verification   string            `json:"verification,omitempty"`
	ProposedAction *string           `json:"proposed_action,omitempty"`
	ProposedParams map[string]string `json:"proposed_params,omitempty"`
	Risk           string            `json:"risk,omitempty"`
	ManualOnly     bool              `json:"manual_only,omitempty"`
	Occurrences    int               `json:"occurrences,omitempty"`
	LogLine        string            `json:"log_line"`
}

// SnapNode holds sanitized node metadata and read-only telemetry for AI chat.
type SnapNode struct {
	NodeID    string            `json:"node_id"`
	Name      string            `json:"name"`
	OS        string            `json:"os"`
	Mode      string            `json:"mode"`
	Online    bool              `json:"online"`
	Services  map[string]string `json:"services"`
	Telemetry *db.NodeTelemetry `json:"telemetry,omitempty"`
}

// SnapAudit is a sanitized recent audit event highlighted in AI replies.
type SnapAudit struct {
	Timestamp string `json:"ts"`
	Event     string `json:"event"`
	Target    string `json:"target"`
}

// SnapCoolifyApp is a sanitized Coolify application status for AI context and display.
type SnapCoolifyApp struct {
	UUID             string `json:"uuid"`
	Name             string `json:"name"`
	Status           string `json:"status"`
	BuildPack        string `json:"build_pack,omitempty"`
	FQDN             string `json:"fqdn,omitempty"`
	UpdatedAt        string `json:"updated_at,omitempty"`
	LastOnlineAt     string `json:"last_online_at,omitempty"`
	ContainerPresent bool   `json:"container_present"`
}

// SnapActivity is a sanitized historical command/login event for AI context.
type SnapActivity struct {
	OccurredAt string `json:"occurred_at"`
	NodeID     string `json:"node_id"`
	User       string `json:"user,omitempty"`
	TargetUser string `json:"target_user,omitempty"`
	Command    string `json:"command,omitempty"`
	Kind       string `json:"kind"`
	Result     string `json:"result,omitempty"`
	Source     string `json:"source,omitempty"`
}

// InfrastructureSnapshot holds sanitized live cluster state for proactive AI chat.
type InfrastructureSnapshot struct {
	RawXML          string
	Allowlists      map[string]catalog.NodeAllowlist
	Nodes           []SnapNode
	RecentAudit     []SnapAudit
	RecentActivity  []SnapActivity
	CoolifyApps     []SnapCoolifyApp
	ActiveIncidents []SnapIncidentSummary
	NodesTotal      int
	NodesOnline     int
	ActiveIncCount  int
}

// BuildInfrastructureSnapshot compiles a sanitized, bounded <INFRASTRUCTURE_SNAPSHOT> block.
func BuildInfrastructureSnapshot(ctx context.Context, store db.Store, nodeFilter string) InfrastructureSnapshot {
	nodes, _ := store.ListNodes()
	incidents, _ := store.ListIncidents()
	audits, _ := store.ListAuditLogs(ctx, 15)
	activities, _ := store.ListActivityEvents(ctx, db.ActivityFilter{NodeID: nodeFilter, Limit: 30})

	now := time.Now().UTC()
	allowlists := make(map[string]catalog.NodeAllowlist)
	var snapNodes []SnapNode
	onlineCount := 0
	for _, n := range nodes {
		if nodeFilter != "" && n.NodeID != nodeFilter {
			continue
		}
		online := !n.LastSeen.IsZero() && now.Sub(n.LastSeen) <= 90*time.Second
		if online {
			onlineCount++
		}
		var telemetry *db.NodeTelemetry
		if n.Telemetry != nil {
			normalized := db.NormalizeNodeTelemetry(*n.Telemetry)
			telemetry = &normalized
		}
		snapNodes = append(snapNodes, SnapNode{
			NodeID:    sanitizeSnapText(n.NodeID, 64),
			Name:      sanitizeSnapText(n.Name, 64),
			OS:        sanitizeSnapText(n.OS, 32),
			Mode:      sanitizeSnapText(n.Mode, 16),
			Online:    online,
			Services:  n.Services,
			Telemetry: telemetry,
		})
		al := catalog.NodeAllowlist{
			Version:            1,
			Mode:               n.Mode,
			NodeID:             n.NodeID,
			Containers:         []string{".*"},
			SystemdUnits:       []string{"docker", "tailscaled", "qemu-guest-agent"},
			JournalVacuumSizes: []string{"200M", "500M", "1G"},
			AllowedVMIDs:       []string{"100"},
		}
		if len(n.Allowlist) > 0 && string(n.Allowlist) != "{}" {
			var parsed catalog.NodeAllowlist
			if json.Unmarshal(n.Allowlist, &parsed) == nil && parsed.NodeID != "" {
				al = parsed
			}
		}
		allowlists[n.NodeID] = al
	}

	var activeIncs []SnapIncidentSummary
	for _, inc := range incidents {
		if db.IsIncidentClosed(inc.Status) {
			continue
		}
		if nodeFilter != "" && inc.NodeID != nodeFilter {
			continue
		}
		risk := ""
		if inc.ProposedAction != nil {
			if spec, ok := catalog.GetSpec(*inc.ProposedAction); ok {
				risk = string(spec.Risk)
			}
		}
		sanitizedParams := make(map[string]string, len(inc.ProposedParams))
		for k, v := range inc.ProposedParams {
			sanitizedParams[sanitizeSnapText(k, 48)] = sanitizeSnapText(v, 128)
		}
		occurrences := inc.Occurrences
		if occurrences <= 0 {
			occurrences = 1
		}
		activeIncs = append(activeIncs, SnapIncidentSummary{
			ID:             inc.ID,
			NodeID:         sanitizeSnapText(inc.NodeID, 64),
			Kind:           sanitizeSnapText(inc.Kind, 32),
			Resource:       sanitizeSnapText(inc.Resource, 64),
			Service:        sanitizeSnapText(inc.Service, 32),
			Status:         inc.Status,
			Diagnosis:      sanitizeSnapText(inc.Diagnosis, 500),
			Remediation:    sanitizeSnapList(inc.Remediation, 8, 240),
			Plan:           sanitizeSnapList(inc.Plan, 10, 400),
			Verification:   sanitizeSnapText(inc.Verification, 400),
			ProposedAction: inc.ProposedAction,
			ProposedParams: sanitizedParams,
			Risk:           risk,
			ManualOnly:     inc.ManualOnly,
			Occurrences:    occurrences,
			LogLine:        sanitizeSnapText(inc.LogLine, 200),
		})
		if len(activeIncs) >= 15 {
			break
		}
	}

	var snapAudits []SnapAudit
	for _, a := range audits {
		snapAudits = append(snapAudits, SnapAudit{
			Timestamp: a.Timestamp.Format(time.RFC3339),
			Event:     sanitizeSnapText(a.Event, 48),
			Target:    sanitizeSnapText(a.TargetID, 64),
		})
	}

	var snapActivities []SnapActivity
	for _, item := range activities {
		snapActivities = append(snapActivities, SnapActivity{
			OccurredAt: item.OccurredAt.UTC().Format(time.RFC3339),
			NodeID:     sanitizeSnapText(item.NodeID, 64),
			User:       sanitizeSnapText(item.User, 64),
			TargetUser: sanitizeSnapText(item.TargetUser, 64),
			Command:    sanitizeSnapText(item.Command, 400),
			Kind:       sanitizeSnapText(item.Kind, 32),
			Result:     sanitizeSnapText(item.Result, 16),
			Source:     sanitizeSnapText(item.Source, 32),
		})
	}

	payload, _ := json.Marshal(map[string]interface{}{
		"generated_at":     now.Format(time.RFC3339),
		"nodes":            snapNodes,
		"active_incidents": activeIncs,
		"recent_audit":     snapAudits,
		"recent_activity":  snapActivities,
	})
	rawStr := string(payload)
	if len(rawStr) > maxSnapshotBytes-64 {
		rawStr = rawStr[:maxSnapshotBytes-64]
	}

	return InfrastructureSnapshot{
		RawXML:          "<INFRASTRUCTURE_SNAPSHOT>\n" + rawStr + "\n</INFRASTRUCTURE_SNAPSHOT>",
		Allowlists:      allowlists,
		Nodes:           snapNodes,
		RecentAudit:     snapAudits,
		RecentActivity:  snapActivities,
		ActiveIncidents: activeIncs,
		NodesTotal:      len(snapNodes),
		NodesOnline:     onlineCount,
		ActiveIncCount:  len(activeIncs),
	}
}

func sanitizeSnapText(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "<INFRASTRUCTURE_SNAPSHOT>", "")
	s = strings.ReplaceAll(s, "</INFRASTRUCTURE_SNAPSHOT>", "")
	s = strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	if len(s) > maxLen {
		s = s[:maxLen]
	}
	return strings.TrimSpace(s)
}

func sanitizeSnapList(items []string, maxItems, maxLen int) []string {
	if len(items) == 0 {
		return nil
	}
	if len(items) > maxItems {
		items = items[:maxItems]
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if v := sanitizeSnapText(item, maxLen); v != "" {
			out = append(out, v)
		}
	}
	return out
}
