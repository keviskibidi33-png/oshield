package telemetry

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DiskUsage is a read-only filesystem capacity sample.
type DiskUsage struct {
	Path        string  `json:"path"`
	TotalBytes  uint64  `json:"total_bytes"`
	UsedBytes   uint64  `json:"used_bytes"`
	UsedPercent float64 `json:"used_percent"`
}

// TemperatureReading is a read-only thermal sensor sample in Celsius.
type TemperatureReading struct {
	Zone    string  `json:"zone"`
	Label   string  `json:"label,omitempty"`
	Celsius float64 `json:"celsius"`
}

// PVEGuest is a read-only Proxmox VM or LXC summary.
type PVEGuest struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	CPUs           int    `json:"cpus,omitempty"`
	MaxMemoryBytes uint64 `json:"max_memory_bytes,omitempty"`
	MaxDiskBytes   uint64 `json:"max_disk_bytes,omitempty"`
}

// PVEStorage is a read-only Proxmox storage summary.
type PVEStorage struct {
	Name           string  `json:"name"`
	Type           string  `json:"type"`
	Status         string  `json:"status"`
	TotalBytes     uint64  `json:"total_bytes,omitempty"`
	UsedBytes      uint64  `json:"used_bytes,omitempty"`
	AvailableBytes uint64  `json:"available_bytes,omitempty"`
	UsedPercent    float64 `json:"used_percent,omitempty"`
}

// PVEStatus holds bounded read-only Proxmox inventory collected via an audit API token.
type PVEStatus struct {
	Version string       `json:"version,omitempty"`
	Node    string       `json:"node,omitempty"`
	Guests  []PVEGuest   `json:"guests,omitempty"`
	Storage []PVEStorage `json:"storage,omitempty"`
}

// DockerContainer is a bounded read-only Docker container summary.
type DockerContainer struct {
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

// ActivityEvent is a sanitized read-only privileged command/login event observed on a node.
type ActivityEvent struct {
	OccurredAt time.Time `json:"occurred_at"`
	User       string    `json:"user,omitempty"`
	TargetUser string    `json:"target_user,omitempty"`
	Command    string    `json:"command,omitempty"`
	Kind       string    `json:"kind"`
	Result     string    `json:"result,omitempty"`
	Source     string    `json:"source,omitempty"`
	TTY        string    `json:"tty,omitempty"`
	Workdir    string    `json:"workdir,omitempty"`
}

// ActivityStatus holds bounded recent activity parsed from read-only host logs.
type ActivityStatus struct {
	Source      string          `json:"source,omitempty"`
	Since       string          `json:"since,omitempty"`
	CollectedAt time.Time       `json:"collected_at"`
	Events      []ActivityEvent `json:"events,omitempty"`
}

// DockerStatus holds the bounded Docker container and Compose project inventory.
type DockerStatus struct {
	Projects   []string          `json:"projects,omitempty"`
	Containers []DockerContainer `json:"containers,omitempty"`
}

// Snapshot is the bounded read-only host telemetry attached to agent heartbeats.
type Snapshot struct {
	CollectedAt       time.Time            `json:"collected_at"`
	Hostname          string               `json:"hostname,omitempty"`
	Kernel            string               `json:"kernel,omitempty"`
	UptimeSeconds     int64                `json:"uptime_seconds,omitempty"`
	Load1             float64              `json:"load1,omitempty"`
	Load5             float64              `json:"load5,omitempty"`
	Load15            float64              `json:"load15,omitempty"`
	CPUUsagePercent   float64              `json:"cpu_usage_percent,omitempty"`
	MemoryTotalBytes  uint64               `json:"memory_total_bytes,omitempty"`
	MemoryUsedBytes   uint64               `json:"memory_used_bytes,omitempty"`
	MemoryUsedPercent float64              `json:"memory_used_percent,omitempty"`
	SwapUsedPercent   float64              `json:"swap_used_percent,omitempty"`
	Disks             []DiskUsage          `json:"disks,omitempty"`
	Temperatures      []TemperatureReading `json:"temperatures,omitempty"`
	FailedUnits       []string             `json:"failed_units,omitempty"`
	SystemState       string               `json:"system_state,omitempty"`
	PVE               *PVEStatus           `json:"pve,omitempty"`
	Docker            *DockerStatus        `json:"docker,omitempty"`
	Activity          *ActivityStatus      `json:"activity,omitempty"`
}

// CommandRunner abstracts read-only systemctl calls for tests.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

type diskSample struct {
	TotalBytes uint64
	FreeBytes  uint64
}

// Collector reads procfs, sysfs, statfs and systemctl state without mutating the host.
type Collector struct {
	mu             sync.Mutex
	procRoot       string
	sysRoot        string
	diskPaths      []string
	runner         CommandRunner
	statFS         func(path string) (diskSample, error)
	pveTokenFile   string
	pveAPIURL      string
	pveCAFile      string
	dockerProxyURL string
	prevTotal      uint64
	prevIdle       uint64
	hasPrevStat    bool
	activitySince  string
	activityMu     sync.Mutex
	activityCache  *ActivityStatus
	activityAt     time.Time
}

// NewCollector creates a read-only telemetry collector for the provided disk paths.
func NewCollector(diskPaths []string) *Collector {
	if len(diskPaths) == 0 {
		diskPaths = []string{"/"}
	}
	return &Collector{
		procRoot:  "/proc",
		sysRoot:   "/sys",
		diskPaths: diskPaths,
		runner: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
		statFS: osStatFS,
	}
}

// EnablePVE attaches a read-only Proxmox audit collector using a token file.
func (c *Collector) EnablePVE(tokenFile, apiURL, caFile string) {
	c.pveTokenFile = strings.TrimSpace(tokenFile)
	c.pveAPIURL = strings.TrimRight(strings.TrimSpace(apiURL), "/")
	c.pveCAFile = strings.TrimSpace(caFile)
}

// EnableDocker attaches a read-only Docker socket proxy inventory collector.
func (c *Collector) EnableDocker(proxyURL string) {
	c.dockerProxyURL = strings.TrimRight(strings.TrimSpace(proxyURL), "/")
}

// EnableActivity attaches the read-only historical command/activity collector.
func (c *Collector) EnableActivity(since string) {
	since = strings.TrimSpace(since)
	if len(since) > 64 || strings.ContainsAny(since, "\r\n") {
		since = ""
	}
	if since == "" {
		since = "7 days ago"
	}
	c.activitySince = since
}

// Collect returns a fresh snapshot of host telemetry. Failures are omitted field-by-field.
func (c *Collector) Collect() Snapshot {
	s := Snapshot{CollectedAt: time.Now().UTC()}
	if host, err := os.Hostname(); err == nil {
		s.Hostname = sanitizeText(host, 64)
	}
	if raw, err := os.ReadFile(filepath.Join(c.procRoot, "sys/kernel/osrelease")); err == nil {
		s.Kernel = sanitizeText(string(raw), 64)
	}
	if raw, err := os.ReadFile(filepath.Join(c.procRoot, "uptime")); err == nil {
		s.UptimeSeconds = int64(parseUptime(raw))
	}
	if raw, err := os.ReadFile(filepath.Join(c.procRoot, "loadavg")); err == nil {
		s.Load1, s.Load5, s.Load15 = parseLoadAvg(raw)
	}
	s.CPUUsagePercent = c.cpuUsagePercent()
	if raw, err := os.ReadFile(filepath.Join(c.procRoot, "meminfo")); err == nil {
		mem := parseMeminfo(raw)
		s.MemoryTotalBytes = mem.totalKB * 1024
		usedKB := uint64(0)
		if mem.totalKB > mem.availableKB {
			usedKB = mem.totalKB - mem.availableKB
		}
		s.MemoryUsedBytes = usedKB * 1024
		if mem.totalKB > 0 {
			s.MemoryUsedPercent = round1(float64(usedKB) / float64(mem.totalKB) * 100)
		}
		if mem.swapTotalKB > 0 {
			swapUsed := uint64(0)
			if mem.swapTotalKB > mem.swapFreeKB {
				swapUsed = mem.swapTotalKB - mem.swapFreeKB
			}
			s.SwapUsedPercent = round1(float64(swapUsed) / float64(mem.swapTotalKB) * 100)
		}
	}

	s.Disks = c.collectDisks()
	s.Temperatures = readTemperatures(c.sysRoot)
	if runtime.GOOS == "linux" {
		s.SystemState, s.FailedUnits = c.systemdStatus()
	}
	if c.pveTokenFile != "" {
		if pve := collectPVEStatus(context.Background(), c.pveTokenFile, c.pveAPIURL, c.pveCAFile); pve != nil {
			s.PVE = pve
		}
	}
	if c.dockerProxyURL != "" {
		if docker := collectDockerStatus(context.Background(), c.dockerProxyURL); docker != nil {
			s.Docker = docker
		}
	}
	if c.activitySince != "" {
		s.Activity = c.collectActivity()
	}
	return s
}

func (c *Collector) collectDisks() []DiskUsage {
	out := make([]DiskUsage, 0, len(c.diskPaths))
	seen := make(map[string]struct{}, len(c.diskPaths))
	for _, path := range c.diskPaths {
		clean := sanitizeText(path, 128)
		if clean == "" {
			continue
		}
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		u, err := c.statFS(path)
		if err != nil || u.TotalBytes == 0 {
			continue
		}
		var used uint64
		if u.TotalBytes > u.FreeBytes {
			used = u.TotalBytes - u.FreeBytes
		}
		out = append(out, DiskUsage{
			Path:        clean,
			TotalBytes:  u.TotalBytes,
			UsedBytes:   used,
			UsedPercent: round1(float64(used) / float64(u.TotalBytes) * 100),
		})
		if len(out) >= 16 {
			break
		}
	}
	return out
}

func (c *Collector) cpuUsagePercent() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	raw, err := os.ReadFile(filepath.Join(c.procRoot, "stat"))
	if err != nil {
		return 0
	}
	total, idle, ok := parseCPUStat(raw)
	if !ok || total == 0 {
		return 0
	}
	if !c.hasPrevStat {
		c.prevTotal = total
		c.prevIdle = idle
		c.hasPrevStat = true
		if total <= idle {
			return 0
		}
		return round1(float64(total-idle) / float64(total) * 100)
	}
	deltaTotal := total - c.prevTotal
	deltaIdle := idle - c.prevIdle
	c.prevTotal = total
	c.prevIdle = idle
	if deltaTotal == 0 || deltaIdle > deltaTotal {
		return 0
	}
	return round1(float64(deltaTotal-deltaIdle) / float64(deltaTotal) * 100)
}

func (c *Collector) systemdStatus() (string, []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := c.runner(ctx, "systemctl", "is-system-running")
	state := sanitizeText(string(out), 32)
	if err != nil && state == "" {
		state = "unknown"
	}
	switch state {
	case "running", "degraded", "starting", "maintenance", "stopping", "offline":
	default:
		state = "unknown"
	}

	ctxFailed, cancelFailed := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelFailed()
	failedOut, _ := c.runner(ctxFailed, "systemctl", "--failed", "--no-legend", "--plain")
	var failed []string
	for _, line := range strings.Split(string(failedOut), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "0") {
			continue
		}
		if !strings.Contains(fields[0], ".") || strings.HasSuffix(fields[0], ":") {
			continue
		}
		unit := sanitizeText(fields[0], 96)
		if unit == "" {
			continue
		}
		failed = append(failed, unit)
		if len(failed) >= 20 {
			break
		}
	}
	return state, failed
}

type memStats struct {
	totalKB     uint64
	availableKB uint64
	swapTotalKB uint64
	swapFreeKB  uint64
}

func parseMeminfo(raw []byte) memStats {
	var m memStats
	var freeKB, buffersKB, cachedKB uint64
	hasAvailable := false
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch strings.TrimSuffix(fields[0], ":") {
		case "MemTotal":
			m.totalKB = value
		case "MemAvailable":
			m.availableKB = value
			hasAvailable = true
		case "MemFree":
			freeKB = value
		case "Buffers":
			buffersKB = value
		case "Cached":
			cachedKB = value
		case "SwapTotal":
			m.swapTotalKB = value
		case "SwapFree":
			m.swapFreeKB = value
		}
	}
	if !hasAvailable {
		m.availableKB = freeKB + buffersKB + cachedKB
	}
	if m.availableKB > m.totalKB {
		m.availableKB = m.totalKB
	}
	if m.swapFreeKB > m.swapTotalKB {
		m.swapFreeKB = m.swapTotalKB
	}
	return m
}

func parseUptime(raw []byte) float64 {
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || value < 0 {
		return 0
	}
	return math.Round(value)
}

func parseLoadAvg(raw []byte) (float64, float64, float64) {
	fields := strings.Fields(string(raw))
	if len(fields) < 3 {
		return 0, 0, 0
	}
	vals := []float64{0, 0, 0}
	for i := 0; i < 3; i++ {
		if v, err := strconv.ParseFloat(fields[i], 64); err == nil && v >= 0 && !math.IsInf(v, 0) && !math.IsNaN(v) {
			vals[i] = math.Round(v*100) / 100
		}
	}
	return vals[0], vals[1], vals[2]
}

func parseCPUStat(raw []byte) (uint64, uint64, bool) {
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "cpu ") {
			continue
		}
		fields := strings.Fields(line)[1:]
		if len(fields) < 4 {
			return 0, 0, false
		}
		var total uint64
		limit := len(fields)
		if limit > 8 {
			limit = 8
		}
		for i := 0; i < limit; i++ {
			v, err := strconv.ParseUint(fields[i], 10, 64)
			if err != nil {
				return 0, 0, false
			}
			total += v
		}
		idle, _ := strconv.ParseUint(fields[3], 10, 64)
		if len(fields) > 4 {
			iowait, _ := strconv.ParseUint(fields[4], 10, 64)
			idle += iowait
		}
		return total, idle, true
	}
	return 0, 0, false
}

func readTemperatures(sysRoot string) []TemperatureReading {
	var out []TemperatureReading
	seen := make(map[string]struct{})
	add := func(zone, label string, raw []byte) {
		if len(out) >= 24 {
			return
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return
		}
		if value > 500 || value < -500 {
			value /= 1000
		}
		if value < -50 || value > 200 {
			return
		}
		celsius := math.Round(value*10) / 10
		zone = sanitizeText(zone, 64)
		if zone == "" {
			return
		}
		cleanLabel := sanitizeText(label, 48)
		upperLabel := strings.ToUpper(cleanLabel)
		// Many Super I/O chips expose unconnected AUXTIN channels and zeroed PCH entries.
		if strings.HasPrefix(upperLabel, "AUXTIN") || strings.Contains(upperLabel, "CALIBRATION") || celsius <= 0 {
			return
		}
		if _, ok := seen[zone]; ok {
			return
		}
		seen[zone] = struct{}{}
		signature := cleanLabel + "|" + strconv.FormatFloat(celsius, 'f', 1, 64)
		if cleanLabel != "" {
			if _, dup := seen[signature]; dup {
				return
			}
			seen[signature] = struct{}{}
		}
		out = append(out, TemperatureReading{
			Zone:    zone,
			Label:   cleanLabel,
			Celsius: celsius,
		})
	}

	thermalFiles, _ := filepath.Glob(filepath.Join(sysRoot, "class/thermal/thermal_zone*/temp"))
	sort.Strings(thermalFiles)
	for _, file := range thermalFiles {
		dir := filepath.Dir(file)
		zone := filepath.Base(dir)
		label := ""
		if raw, err := os.ReadFile(filepath.Join(dir, "type")); err == nil {
			label = string(raw)
		}
		if raw, err := os.ReadFile(file); err == nil {
			add(zone, label, raw)
		}
	}

	hwmonFiles, _ := filepath.Glob(filepath.Join(sysRoot, "class/hwmon/hwmon*/temp*_input"))
	sort.Strings(hwmonFiles)
	for _, file := range hwmonFiles {
		dir := filepath.Dir(file)
		hwmon := filepath.Base(dir)
		zone := hwmon + "/" + strings.TrimSuffix(filepath.Base(file), "_input")
		label := ""
		if raw, err := os.ReadFile(filepath.Join(dir, strings.TrimSuffix(filepath.Base(file), "_input")+"_label")); err == nil {
			label = string(raw)
		}
		if label == "" {
			if raw, err := os.ReadFile(filepath.Join(dir, "name")); err == nil {
				label = string(raw)
			}
		}
		if raw, err := os.ReadFile(file); err == nil {
			add(zone, label, raw)
		}
	}
	return out
}

func sanitizeText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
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

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10) / 10
}
