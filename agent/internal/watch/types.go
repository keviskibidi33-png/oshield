package watch

// Anomaly represents a detected infrastructure issue on the host.
type Anomaly struct {
	Kind     string // "docker_down", "docker_unhealthy", "docker_restart_loop", "disk_warning", "disk_critical", "vm_down"
	Resource string // container name, mount path, or vmid
	Severity string // "warning" | "critical"
	Service  string // "docker", "system", "pve"
	Summary  string
}
