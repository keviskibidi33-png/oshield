package db

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"
)

func TestNormalizeNodeTelemetryBoundsAndSanitizes(t *testing.T) {
	now := time.Now().UTC()
	raw := NodeTelemetry{
		CollectedAt:      now,
		Hostname:         "  vm100\x00\nprod  ",
		Kernel:           strings.Repeat("k", 80),
		UptimeSeconds:    -5,
		CPUUsagePercent:  155,
		MemoryTotalBytes: 1000,
		MemoryUsedBytes:  2000,
		SwapUsedPercent:  -10,
		SystemState:      "compromised",
		Disks: []DiskTelemetry{
			{Path: " / ", TotalBytes: 1000, UsedBytes: 2000, UsedPercent: 12},
			{Path: "", TotalBytes: 10},
		},
		Temperatures: []TemperatureTelemetry{
			{Zone: "thermal_zone0", Label: "pkg\n", Celsius: 40.55},
			{Zone: "bad", Celsius: math.NaN()},
			{Zone: "hot", Celsius: 400},
		},
		FailedUnits: []string{"docker.service", "docker.service", "", "postgresql.service\n"},
	}
	got := NormalizeNodeTelemetry(raw)
	if got.Hostname != "vm100 prod" || len(got.Kernel) != 64 {
		t.Fatalf("unexpected sanitized host/kernel: %+v", got)
	}
	if got.UptimeSeconds != 0 || got.CPUUsagePercent != 100 || got.SwapUsedPercent != 0 {
		t.Fatalf("unexpected clamped values: %+v", got)
	}
	if got.MemoryUsedBytes != 1000 || got.MemoryUsedPercent != 100 {
		t.Fatalf("unexpected memory bounds: %+v", got)
	}
	if got.SystemState != "unknown" {
		t.Fatalf("expected unknown system state, got %q", got.SystemState)
	}
	if len(got.Disks) != 1 || got.Disks[0].Path != "/" || got.Disks[0].UsedPercent != 100 {
		t.Fatalf("unexpected disks: %+v", got.Disks)
	}
	if len(got.Temperatures) != 2 || got.Temperatures[0].Celsius != 40.6 || got.Temperatures[0].Label != "pkg" || got.Temperatures[1].Celsius != 200 {
		t.Fatalf("unexpected temperatures: %+v", got.Temperatures)
	}
	if len(got.FailedUnits) != 2 || got.FailedUnits[1] != "postgresql.service" {
		t.Fatalf("unexpected failed units: %+v", got.FailedUnits)
	}
}

func TestNormalizeNodeTelemetryPVEBounds(t *testing.T) {
	tel := NodeTelemetry{
		CollectedAt: time.Now().UTC(),
		PVE: &PVEStatusTelemetry{
			Version: "9.3.1\x00",
			Node:    "pve",
			Guests: []PVEGuestTelemetry{
				{ID: 0, Name: "invalid"},
				{ID: 100, Name: "ubuntu-geofal", Type: "qemu", Status: "running", CPUs: 9999},
				{ID: 101, Name: "pbs", Type: "lxc", Status: "weird"},
			},
			Storage: []PVEStorageTelemetry{
				{Name: "local", Type: "dir", Status: "active", TotalBytes: 1000, UsedBytes: 2000},
				{Name: "", Type: "dir", Status: "active"},
			},
		},
	}
	got := NormalizeNodeTelemetry(tel)
	if got.PVE == nil || got.PVE.Version != "9.3.1" || len(got.PVE.Guests) != 2 || got.PVE.Guests[0].CPUs != 1024 || got.PVE.Guests[1].Status != "unknown" {
		t.Fatalf("unexpected normalized PVE inventory: %+v", got.PVE)
	}
	if len(got.PVE.Storage) != 1 || got.PVE.Storage[0].UsedBytes != 1000 || got.PVE.Storage[0].UsedPercent != 100 {
		t.Fatalf("unexpected normalized PVE storage: %+v", got.PVE.Storage)
	}
}

func TestMemoryStoreTelemetrySurvivesDiscoveryAndLists(t *testing.T) {
	store := NewMemoryStore()
	now := time.Now().UTC()
	if err := store.RegisterNode(Node{NodeID: "vm100", Name: "ubuntu-geofal", LastSeen: now}); err != nil {
		t.Fatal(err)
	}
	tel := NodeTelemetry{
		CollectedAt:      now,
		Hostname:         "ubuntu-geofal",
		CPUUsagePercent:  22.5,
		MemoryTotalBytes: 4096,
		MemoryUsedBytes:  1024,
		Temperatures:     []TemperatureTelemetry{{Zone: "thermal_zone0", Label: "x86_pkg_temp", Celsius: 42.5}},
		SystemState:      "running",
	}
	if err := store.UpdateNodeTelemetry(context.Background(), "vm100", tel); err != nil {
		t.Fatal(err)
	}
	// Discovery after an agent restart must not wipe the last telemetry snapshot.
	if err := store.RegisterNode(Node{NodeID: "vm100", Name: "ubuntu-geofal-2", LastSeen: now}); err != nil {
		t.Fatal(err)
	}
	nodes, err := store.ListNodes()
	if err != nil || len(nodes) != 1 || nodes[0].Telemetry == nil {
		t.Fatalf("expected node telemetry to persist, got %+v (err=%v)", nodes, err)
	}
	if nodes[0].Telemetry.CPUUsagePercent != 22.5 || len(nodes[0].Telemetry.Temperatures) != 1 {
		t.Fatalf("unexpected stored telemetry: %+v", nodes[0].Telemetry)
	}
}
