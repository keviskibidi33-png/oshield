package telemetry

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseMeminfoAndCPUStat(t *testing.T) {
	mem := parseMeminfo([]byte("MemTotal:       8000000 kB\nMemAvailable:   2000000 kB\nSwapTotal:      1000000 kB\nSwapFree:        250000 kB\n"))
	if mem.totalKB != 8000000 || mem.availableKB != 2000000 || mem.swapTotalKB != 1000000 || mem.swapFreeKB != 250000 {
		t.Fatalf("unexpected meminfo: %+v", mem)
	}
	fallback := parseMeminfo([]byte("MemTotal: 4000 kB\nMemFree: 1000 kB\nBuffers: 500 kB\nCached: 500 kB\n"))
	if fallback.availableKB != 2000 {
		t.Fatalf("expected fallback available memory 2000, got %+v", fallback)
	}

	total, idle, ok := parseCPUStat([]byte("cpu  100 20 30 800 50 0 0 0 0 0\ncpu0 1 2 3 4\n"))
	if !ok || total != 1000 || idle != 850 {
		t.Fatalf("unexpected cpu stat total=%d idle=%d ok=%v", total, idle, ok)
	}
}

func TestCollectorCollectsHostMetricsAndTemperatures(t *testing.T) {
	proc := t.TempDir()
	sys := t.TempDir()
	writeFile(t, filepath.Join(proc, "sys/kernel/osrelease"), "6.8.0-test\n")
	writeFile(t, filepath.Join(proc, "uptime"), "12345.67 999.00\n")
	writeFile(t, filepath.Join(proc, "loadavg"), "0.75 0.50 0.25 1/100 123\n")
	writeFile(t, filepath.Join(proc, "meminfo"), "MemTotal: 1000000 kB\nMemAvailable: 250000 kB\nSwapTotal: 200000 kB\nSwapFree: 100000 kB\n")
	writeFile(t, filepath.Join(proc, "stat"), "cpu  500 0 100 400 0 0 0 0 0 0\n")

	thermalDir := filepath.Join(sys, "class/thermal/thermal_zone0")
	writeFile(t, filepath.Join(thermalDir, "temp"), "42500\n")
	writeFile(t, filepath.Join(thermalDir, "type"), "x86_pkg_temp\n")
	hwmonDir := filepath.Join(sys, "class/hwmon/hwmon0")
	writeFile(t, filepath.Join(hwmonDir, "temp1_input"), "39000\n")
	writeFile(t, filepath.Join(hwmonDir, "temp1_label"), "Package id 0\n")
	writeFile(t, filepath.Join(hwmonDir, "temp2_input"), "99000\n")
	writeFile(t, filepath.Join(hwmonDir, "temp2_label"), "AUXTIN0\n")
	writeFile(t, filepath.Join(hwmonDir, "temp3_input"), "0\n")
	writeFile(t, filepath.Join(hwmonDir, "temp3_label"), "PCH_CHIP_TEMP\n")
	writeFile(t, filepath.Join(hwmonDir, "name"), "coretemp\n")

	c := &Collector{
		procRoot:  proc,
		sysRoot:   sys,
		diskPaths: []string{"/", "/var/lib/docker", "/"},
		runner: func(context.Context, string, ...string) ([]byte, error) {
			return nil, nil
		},
		statFS: func(path string) (diskSample, error) {
			return diskSample{TotalBytes: 1000, FreeBytes: 400}, nil
		},
	}

	snap := c.Collect()
	if snap.Kernel != "6.8.0-test" || snap.UptimeSeconds != 12346 {
		t.Fatalf("unexpected host fields: %+v", snap)
	}
	if snap.Load1 != 0.75 || snap.Load5 != 0.5 || snap.Load15 != 0.25 {
		t.Fatalf("unexpected load averages: %+v", snap)
	}
	if snap.MemoryTotalBytes != 1000000*1024 || snap.MemoryUsedBytes != 750000*1024 || snap.MemoryUsedPercent != 75 {
		t.Fatalf("unexpected memory fields: %+v", snap)
	}
	if snap.SwapUsedPercent != 50 {
		t.Fatalf("unexpected swap percent: %+v", snap)
	}
	if snap.CPUUsagePercent != 60 {
		t.Fatalf("expected initial CPU average 60%%, got %v", snap.CPUUsagePercent)
	}
	if len(snap.Disks) != 2 || snap.Disks[0].UsedPercent != 60 {
		t.Fatalf("unexpected disks: %+v", snap.Disks)
	}
	if len(snap.Temperatures) != 2 {
		t.Fatalf("expected 2 temperature readings, got %+v", snap.Temperatures)
	}
	if snap.Temperatures[0].Celsius != 42.5 || snap.Temperatures[0].Label != "x86_pkg_temp" {
		t.Fatalf("unexpected thermal reading: %+v", snap.Temperatures[0])
	}
	if snap.Temperatures[1].Celsius != 39 || snap.Temperatures[1].Label != "Package id 0" {
		t.Fatalf("unexpected hwmon reading: %+v", snap.Temperatures[1])
	}
}

func TestCPUUsageUsesDeltaBetweenSamples(t *testing.T) {
	proc := t.TempDir()
	path := filepath.Join(proc, "stat")
	writeFile(t, path, "cpu  100 0 0 100 0 0 0 0\n")
	c := &Collector{procRoot: proc, hasPrevStat: false}
	if got := c.cpuUsagePercent(); got != 50 {
		t.Fatalf("expected initial average 50, got %v", got)
	}
	// 100 total ticks later, 80 busy and 20 idle => 80% in the interval.
	writeFile(t, path, "cpu  180 0 0 120 0 0 0 0\n")
	if got := c.cpuUsagePercent(); got != 80 {
		t.Fatalf("expected interval CPU 80, got %v", got)
	}
}

func TestSystemdStatusParsesFailedUnits(t *testing.T) {
	c := &Collector{
		runner: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name != "systemctl" {
				t.Fatalf("unexpected command %q", name)
			}
			if len(args) > 0 && args[0] == "is-system-running" {
				return []byte("degraded\n"), nil
			}
			return []byte("docker.service loaded failed failed Docker\npostgresql.service loaded failed failed PostgreSQL\nNOTICE: 3 units\n"), nil
		},
	}
	state, failed := c.systemdStatus()
	if state != "degraded" {
		t.Fatalf("expected degraded state, got %q", state)
	}
	if len(failed) != 2 || failed[0] != "docker.service" || failed[1] != "postgresql.service" {
		t.Fatalf("unexpected failed units: %+v", failed)
	}
}

func TestSystemdStatusKeepsBoundedSanitizedOutput(t *testing.T) {
	long := strings.Repeat("a", 200) + ".service\n"
	c := &Collector{
		runner: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if len(args) > 0 && args[0] == "is-system-running" {
				return []byte("unexpected-state\n"), nil
			}
			return []byte("\x00" + long + "unit.service\n"), nil
		},
	}
	state, failed := c.systemdStatus()
	if state != "unknown" {
		t.Fatalf("expected unknown state, got %q", state)
	}
	if len(failed) != 2 || len(failed[0]) > 96 || strings.ContainsRune(failed[0], 0) {
		t.Fatalf("expected sanitized bounded units, got %+v", failed)
	}
}

func TestCollectorTimestampIsUTC(t *testing.T) {
	c := &Collector{procRoot: t.TempDir(), sysRoot: t.TempDir(), diskPaths: []string{"/nonexistent"}, statFS: osStatFS}
	snap := c.Collect()
	if snap.CollectedAt.IsZero() || snap.CollectedAt.Location() != time.UTC {
		t.Fatalf("expected UTC collection timestamp, got %v", snap.CollectedAt)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
