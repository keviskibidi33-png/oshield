package db

import (
	"context"
	"math"
	"strings"
	"time"
)

// DiskTelemetry is a bounded read-only filesystem capacity sample exposed by a node.
type DiskTelemetry struct {
	Path        string  `json:"path"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

// TemperatureTelemetry is a bounded read-only thermal sensor sample in Celsius.
type TemperatureTelemetry struct {
	Zone    string  `json:"zone"`
	Label   string  `json:"label,omitempty"`
	Celsius float64 `json:"celsius"`
}

// PVEGuestTelemetry is a read-only Proxmox VM or LXC summary.
type PVEGuestTelemetry struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	CPUs           int    `json:"cpus,omitempty"`
	MaxMemoryBytes uint64 `json:"max_memory_bytes,omitempty"`
	MaxDiskBytes   uint64 `json:"max_disk_bytes,omitempty"`
}

// PVEStorageTelemetry is a read-only Proxmox storage summary.
type PVEStorageTelemetry struct {
	Name           string  `json:"name"`
	Type           string  `json:"type"`
	Status         string  `json:"status"`
	TotalBytes     uint64  `json:"total_bytes,omitempty"`
	UsedBytes      uint64  `json:"used_bytes,omitempty"`
	AvailableBytes uint64  `json:"available_bytes,omitempty"`
	UsedPercent    float64 `json:"used_percent,omitempty"`
}

// PVEStatusTelemetry is the bounded read-only Proxmox inventory exposed by a PVE node.
type PVEStatusTelemetry struct {
	Version string                `json:"version,omitempty"`
	Node    string                `json:"node,omitempty"`
	Guests  []PVEGuestTelemetry   `json:"guests,omitempty"`
	Storage []PVEStorageTelemetry `json:"storage,omitempty"`
}

// DockerContainerTelemetry is a read-only Docker container summary.
type DockerContainerTelemetry struct {
	Name            string   `json:"name"`
	Image           string   `json:"image,omitempty"`
	State           string   `json:"state"`
	Status          string   `json:"status,omitempty"`
	Project         string   `json:"project,omitempty"`
	Service         string   `json:"service,omitempty"`
	Health          string   `json:"health,omitempty"`
	Ports           []string `json:"ports,omitempty"`
	CoolifyResource string   `json:"coolify_resource,omitempty"`
	CoolifyProject  string   `json:"coolify_project,omitempty"`
	CoolifyService  string   `json:"coolify_service,omitempty"`
}

// DockerStatusTelemetry is the bounded read-only Docker/Compose inventory exposed by a node.
type DockerStatusTelemetry struct {
	Projects   []string                   `json:"projects,omitempty"`
	Containers []DockerContainerTelemetry `json:"containers,omitempty"`
}

// NodeTelemetry is the normalized, secret-free host telemetry reported by ozyagent.
type NodeTelemetry struct {
	CollectedAt       time.Time              `json:"collected_at"`
	Hostname          string                 `json:"hostname,omitempty"`
	Kernel            string                 `json:"kernel,omitempty"`
	UptimeSeconds     int64                  `json:"uptime_seconds,omitempty"`
	Load1             float64                `json:"load1,omitempty"`
	Load5             float64                `json:"load5,omitempty"`
	Load15            float64                `json:"load15,omitempty"`
	CPUUsagePercent   float64                `json:"cpu_usage_percent,omitempty"`
	MemoryTotalBytes  uint64                 `json:"memory_total_bytes,omitempty"`
	MemoryUsedBytes   uint64                 `json:"memory_used_bytes,omitempty"`
	MemoryUsedPercent float64                `json:"memory_used_percent,omitempty"`
	SwapUsedPercent   float64                `json:"swap_used_percent,omitempty"`
	Disks             []DiskTelemetry        `json:"disks,omitempty"`
	Temperatures      []TemperatureTelemetry `json:"temperatures,omitempty"`
	FailedUnits       []string               `json:"failed_units,omitempty"`
	SystemState       string                 `json:"system_state,omitempty"`
	PVE               *PVEStatusTelemetry    `json:"pve,omitempty"`
	Docker            *DockerStatusTelemetry `json:"docker,omitempty"`
	Activity          *ActivityTelemetry     `json:"activity,omitempty"`
}

// NormalizeNodeTelemetry bounds and sanitizes agent-reported telemetry before persistence or API exposure.
func NormalizeNodeTelemetry(t NodeTelemetry) NodeTelemetry {
	now := time.Now().UTC()
	out := NodeTelemetry{
		CollectedAt:       now,
		Hostname:          sanitizeTelemetryText(t.Hostname, 64),
		Kernel:            sanitizeTelemetryText(t.Kernel, 64),
		UptimeSeconds:     clampInt64(t.UptimeSeconds, 0, 10*365*24*3600),
		Load1:             clampFloat(t.Load1, 0, 100000),
		Load5:             clampFloat(t.Load5, 0, 100000),
		Load15:            clampFloat(t.Load15, 0, 100000),
		CPUUsagePercent:   roundTelemetry(clampFloat(t.CPUUsagePercent, 0, 100)),
		MemoryTotalBytes:  t.MemoryTotalBytes,
		MemoryUsedPercent: roundTelemetry(clampFloat(t.MemoryUsedPercent, 0, 100)),
		SwapUsedPercent:   roundTelemetry(clampFloat(t.SwapUsedPercent, 0, 100)),
		SystemState:       normalizeSystemState(t.SystemState),
	}
	if !t.CollectedAt.IsZero() && math.Abs(now.Sub(t.CollectedAt).Hours()) <= 24 {
		out.CollectedAt = t.CollectedAt.UTC()
	}
	used := t.MemoryUsedBytes
	if out.MemoryTotalBytes > 0 && used > out.MemoryTotalBytes {
		used = out.MemoryTotalBytes
	}
	out.MemoryUsedBytes = used
	if out.MemoryTotalBytes > 0 && out.MemoryUsedBytes > 0 {
		out.MemoryUsedPercent = roundTelemetry(float64(out.MemoryUsedBytes) / float64(out.MemoryTotalBytes) * 100)
	}

	for _, d := range t.Disks {
		if len(out.Disks) >= 16 {
			break
		}
		path := sanitizeTelemetryText(d.Path, 128)
		if path == "" || d.TotalBytes == 0 {
			continue
		}
		usedBytes := d.UsedBytes
		if usedBytes > d.TotalBytes {
			usedBytes = d.TotalBytes
		}
		pct := roundTelemetry(float64(usedBytes) / float64(d.TotalBytes) * 100)
		out.Disks = append(out.Disks, DiskTelemetry{
			Path:        path,
			TotalBytes:  d.TotalBytes,
			UsedBytes:   usedBytes,
			UsedPercent: pct,
		})
	}

	for _, temp := range t.Temperatures {
		if len(out.Temperatures) >= 24 {
			break
		}
		zone := sanitizeTelemetryText(temp.Zone, 64)
		if zone == "" || math.IsNaN(temp.Celsius) || math.IsInf(temp.Celsius, 0) {
			continue
		}
		celsius := clampFloat(temp.Celsius, -100, 200)
		out.Temperatures = append(out.Temperatures, TemperatureTelemetry{
			Zone:    zone,
			Label:   sanitizeTelemetryText(temp.Label, 48),
			Celsius: roundTelemetry(celsius),
		})
	}

	seenUnits := make(map[string]struct{})
	for _, unit := range t.FailedUnits {
		if len(out.FailedUnits) >= 20 {
			break
		}
		clean := sanitizeTelemetryText(unit, 96)
		if clean == "" {
			continue
		}
		if _, dup := seenUnits[clean]; dup {
			continue
		}
		seenUnits[clean] = struct{}{}
		out.FailedUnits = append(out.FailedUnits, clean)
	}

	if t.PVE != nil {
		pve := &PVEStatusTelemetry{
			Version: sanitizeTelemetryText(t.PVE.Version, 32),
			Node:    sanitizeTelemetryText(t.PVE.Node, 64),
		}
		for _, g := range t.PVE.Guests {
			if len(pve.Guests) >= 64 {
				break
			}
			if g.ID <= 0 || g.ID > 999999 {
				continue
			}
			kind := strings.ToLower(strings.TrimSpace(g.Type))
			if kind != "qemu" && kind != "lxc" {
				kind = "unknown"
			}
			status := strings.ToLower(strings.TrimSpace(g.Status))
			switch status {
			case "running", "stopped", "paused", "suspended":
			default:
				status = "unknown"
			}
			pve.Guests = append(pve.Guests, PVEGuestTelemetry{
				ID:             g.ID,
				Name:           sanitizeTelemetryText(g.Name, 64),
				Type:           kind,
				Status:         status,
				CPUs:           int(clampInt64(int64(g.CPUs), 0, 1024)),
				MaxMemoryBytes: g.MaxMemoryBytes,
				MaxDiskBytes:   g.MaxDiskBytes,
			})
		}
		for _, st := range t.PVE.Storage {
			if len(pve.Storage) >= 32 {
				break
			}
			name := sanitizeTelemetryText(st.Name, 64)
			if name == "" {
				continue
			}
			status := strings.ToLower(strings.TrimSpace(st.Status))
			switch status {
			case "active", "inactive", "disabled":
			default:
				status = "unknown"
			}
			used := st.UsedBytes
			if st.TotalBytes > 0 && used > st.TotalBytes {
				used = st.TotalBytes
			}
			pct := 0.0
			if st.TotalBytes > 0 {
				pct = roundTelemetry(float64(used) / float64(st.TotalBytes) * 100)
			}
			pve.Storage = append(pve.Storage, PVEStorageTelemetry{
				Name:           name,
				Type:           sanitizeTelemetryText(st.Type, 32),
				Status:         status,
				TotalBytes:     st.TotalBytes,
				UsedBytes:      used,
				AvailableBytes: st.AvailableBytes,
				UsedPercent:    pct,
			})
		}
		if pve.Version != "" || pve.Node != "" || len(pve.Guests) > 0 || len(pve.Storage) > 0 {
			out.PVE = pve
		}
	}

	if t.Docker != nil {
		docker := &DockerStatusTelemetry{}
		seenProjects := make(map[string]struct{})
		addProject := func(name string) {
			name = sanitizeTelemetryText(name, 96)
			if name == "" || len(docker.Projects) >= 64 {
				return
			}
			if _, ok := seenProjects[name]; ok {
				return
			}
			seenProjects[name] = struct{}{}
			docker.Projects = append(docker.Projects, name)
		}
		for _, p := range t.Docker.Projects {
			addProject(p)
		}
		for _, c := range t.Docker.Containers {
			if len(docker.Containers) >= 120 {
				break
			}
			name := sanitizeTelemetryText(c.Name, 128)
			if name == "" {
				continue
			}
			state := strings.ToLower(strings.TrimSpace(c.State))
			switch state {
			case "running", "exited", "created", "paused", "restarting", "removing", "dead":
			default:
				state = "unknown"
			}
			health := strings.ToLower(strings.TrimSpace(c.Health))
			switch health {
			case "healthy", "unhealthy", "starting":
			default:
				health = ""
			}
			project := sanitizeTelemetryText(c.Project, 96)
			if project != "" {
				addProject(project)
			}
			var ports []string
			for _, p := range c.Ports {
				if len(ports) >= 16 {
					break
				}
				cleanPort := sanitizeTelemetryText(p, 32)
				if cleanPort == "" {
					continue
				}
				ports = append(ports, cleanPort)
			}
			docker.Containers = append(docker.Containers, DockerContainerTelemetry{
				Name:            name,
				Image:           sanitizeTelemetryText(c.Image, 160),
				State:           state,
				Status:          sanitizeTelemetryText(c.Status, 96),
				Project:         project,
				Service:         sanitizeTelemetryText(c.Service, 96),
				Health:          health,
				Ports:           ports,
				CoolifyResource: sanitizeTelemetryText(c.CoolifyResource, 96),
				CoolifyProject:  sanitizeTelemetryText(c.CoolifyProject, 96),
				CoolifyService:  sanitizeTelemetryText(c.CoolifyService, 96),
			})
		}
		if len(docker.Projects) > 0 || len(docker.Containers) > 0 {
			out.Docker = docker
		}
	}

	if t.Activity != nil {
		activity := &ActivityTelemetry{
			Source:      sanitizeTelemetryText(t.Activity.Source, 48),
			Since:       sanitizeTelemetryText(t.Activity.Since, 48),
			CollectedAt: t.Activity.CollectedAt.UTC(),
		}
		for _, ev := range t.Activity.Events {
			if len(activity.Events) >= 80 {
				break
			}
			if ev.OccurredAt.IsZero() {
				continue
			}
			occurred := ev.OccurredAt.UTC()
			if occurred.After(now.Add(5 * time.Minute)) {
				occurred = now
			}
			kind := strings.ToLower(strings.TrimSpace(ev.Kind))
			switch kind {
			case "command", "session", "auth", "privilege_denied", "audit", "log":
			default:
				kind = "log"
			}
			result := strings.ToLower(strings.TrimSpace(ev.Result))
			switch result {
			case "ok", "failed", "denied", "unknown":
			default:
				result = "unknown"
			}
			user := sanitizeTelemetryText(ev.User, 64)
			target := sanitizeTelemetryText(ev.TargetUser, 64)
			command := sanitizeTelemetryText(ev.Command, 400)
			if user == "" && target == "" && command == "" {
				continue
			}
			activity.Events = append(activity.Events, ActivityEvent{
				OccurredAt: occurred,
				User:       user,
				TargetUser: target,
				Command:    command,
				Kind:       kind,
				Result:     result,
				Source:     sanitizeTelemetryText(ev.Source, 32),
				TTY:        sanitizeTelemetryText(ev.TTY, 64),
				Workdir:    sanitizeTelemetryText(ev.Workdir, 128),
			})
		}
		if len(activity.Events) > 0 {
			out.Activity = activity
		}
	}
	return out
}

func sanitizeTelemetryText(s string, maxLen int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxLen {
		s = strings.TrimSpace(s[:maxLen])
	}
	return s
}

func normalizeSystemState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "running", "degraded", "starting", "maintenance", "stopping", "offline":
		return strings.ToLower(strings.TrimSpace(state))
	default:
		return "unknown"
	}
}

func clampFloat(v, min, max float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func clampInt64(v, min, max int64) int64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func roundTelemetry(v float64) float64 {
	return math.Round(v*10) / 10
}

// UpdateNodeTelemetry stores the latest normalized telemetry snapshot for a node.
func (ms *MemoryStore) UpdateNodeTelemetry(_ context.Context, nodeID string, tel NodeTelemetry) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	n, ok := ms.nodes[nodeID]
	if !ok {
		n = Node{NodeID: nodeID, Name: nodeID, Services: map[string]string{}, LastSeen: time.Now().UTC()}
	}
	tel = NormalizeNodeTelemetry(tel)
	n.Telemetry = &tel
	ms.nodes[nodeID] = n
	return nil
}
