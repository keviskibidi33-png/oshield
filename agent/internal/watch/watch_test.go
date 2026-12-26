package watch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDockerWatcherDetectsFailuresAndRestartLoop(t *testing.T) {
	restarts := 1
	mux := http.NewServeMux()
	mux.HandleFunc("GET /containers/json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]dockerContainer{
			{ID: "c1", Names: []string{"/supabase-auth-1"}, State: "exited", Status: "Exited (1) 3s ago"},
			{ID: "c2", Names: []string{"/coolify-proxy"}, State: "running", Status: "Up 2m (unhealthy)"},
			{ID: "c3", Names: []string{"/ozymem-1"}, State: "running", Status: "Up 10s"},
			{ID: "c4", Names: []string{"/ignored-migrator"}, State: "dead", Status: "Dead"},
		})
	})
	mux.HandleFunc("GET /containers/c1/json", func(w http.ResponseWriter, r *http.Request) {
		var d dockerInspect
		d.RestartCount = 0
		d.State.Status = "exited"
		d.State.ExitCode = 1
		_ = json.NewEncoder(w).Encode(d)
	})
	mux.HandleFunc("GET /containers/c2/json", func(w http.ResponseWriter, r *http.Request) {
		var d dockerInspect
		d.State.Status = "running"
		d.State.Health = &struct {
			Status string `json:"Status"`
		}{Status: "unhealthy"}
		_ = json.NewEncoder(w).Encode(d)
	})
	mux.HandleFunc("GET /containers/c3/json", func(w http.ResponseWriter, r *http.Request) {
		var d dockerInspect
		d.RestartCount = restarts
		d.State.Status = "running"
		_ = json.NewEncoder(w).Encode(d)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	w := NewDockerWatcher(srv.URL, "ignored-migrator")
	now := time.Now().UTC()
	w.nowFn = func() time.Time { return now }

	anoms, err := w.CheckOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(anoms) != 2 {
		t.Fatalf("expected 2 anomalies (down + unhealthy), got %d: %+v", len(anoms), anoms)
	}

	// Simulate 3 restarts on c3 within 5 minutes
	restarts = 4
	now = now.Add(1 * time.Minute)
	anoms, err = w.CheckOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	foundLoop := false
	for _, a := range anoms {
		if a.Kind == "docker_restart_loop" && a.Resource == "ozymem-1" {
			foundLoop = true
		}
	}
	if !foundLoop {
		t.Fatalf("expected docker_restart_loop for ozymem-1, got %+v", anoms)
	}
}

func TestDiskWatcherThresholdsAndHysteresis(t *testing.T) {
	usedPct := 96.0
	w := NewDiskWatcher([]string{"/"})
	w.statFn = func(path string) (DiskUsage, error) {
		total := uint64(1000)
		free := uint64(1000 - usedPct*10)
		return DiskUsage{TotalBytes: total, FreeBytes: free}, nil
	}

	// 96% -> critical
	if got := w.CheckOnce(); len(got) != 1 || got[0].Kind != "disk_critical" {
		t.Fatalf("expected disk_critical, got %+v", got)
	}

	// 82% -> still alerting (hysteresis < 80%)
	usedPct = 82.0
	if got := w.CheckOnce(); len(got) != 1 {
		t.Fatalf("expected hysteresis alert at 82%%, got %+v", got)
	}

	// 75% -> cleared
	usedPct = 75.0
	if got := w.CheckOnce(); len(got) != 0 {
		t.Fatalf("expected cleared alert at 75%%, got %+v", got)
	}
}

func TestPVEWatcher(t *testing.T) {
	w := NewPVEWatcher([]string{"100"})
	w.runner = func(_ context.Context, name string, args ...string) ([]byte, error) {
		return nil, errors.New("signal: killed")
	}
	// A transient probe failure must not be reported as vm_down.
	for i := 0; i < pveFailureThreshold-1; i++ {
		if got := w.CheckOnce(context.Background()); len(got) != 0 {
			t.Fatalf("probe failure %d should be retried, got %+v", i+1, got)
		}
	}
	got := w.CheckOnce(context.Background())
	if len(got) != 1 || got[0].Kind != "pve_probe_failed" || !strings.Contains(got[0].Summary, "desconocido") {
		t.Fatalf("expected pve_probe_failed after repeated failures, got %+v", got)
	}

	w.runner = func(_ context.Context, name string, args ...string) ([]byte, error) {
		return []byte("status: stopped\n"), nil
	}
	got = w.CheckOnce(context.Background())
	if len(got) != 1 || got[0].Kind != "vm_down" || !strings.Contains(got[0].Summary, "stopped") {
		t.Fatalf("expected vm_down anomaly, got %+v", got)
	}

	w.runner = func(_ context.Context, name string, args ...string) ([]byte, error) {
		return []byte("status: running\n"), nil
	}
	if got := w.CheckOnce(context.Background()); len(got) != 0 {
		t.Fatalf("expected no anomalies when running, got %+v", got)
	}
}
