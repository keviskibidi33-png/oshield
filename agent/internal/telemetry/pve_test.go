package telemetry

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCollectPVEStatusReadOnlyInventory(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "pve-audit.token")
	if err := os.WriteFile(tokenFile, []byte("ozyshield-audit@pve!readonly=secret-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	respond := func(path string, data interface{}) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("Authorization"); got != "PVEAPIToken=ozyshield-audit@pve!readonly=secret-token" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
		})
	}
	respond("/api2/json/version", map[string]string{"version": "9.3.1", "release": "9.3"})
	respond("/api2/json/nodes", []map[string]string{{"node": "pve", "status": "online"}})
	respond("/api2/json/nodes/pve/qemu", []map[string]interface{}{{"vmid": 100, "name": "ubuntu-geofal", "status": "running", "cpus": 2, "maxmem": 2048, "maxdisk": 4096}})
	respond("/api2/json/nodes/pve/lxc", []map[string]interface{}{{"vmid": 101, "name": "pbs", "status": "stopped", "cpus": 1, "maxmem": 512, "maxdisk": 1024}})
	respond("/api2/json/nodes/pve/storage", []map[string]interface{}{
		{"storage": "local", "type": "dir", "active": 1, "enabled": 1, "total": 1000, "used": 250, "avail": 750},
		{"storage": "offline", "type": "lvm", "active": 0, "enabled": 1, "total": 0, "used": 0, "avail": 0},
		{"storage": "disabled", "type": "dir", "active": 0, "enabled": 0, "total": 0, "used": 0, "avail": 0},
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	got := collectPVEStatus(t.Context(), tokenFile, srv.URL, "")
	if got == nil {
		t.Fatal("expected PVE status")
	}
	if got.Version != "9.3.1" || got.Node != "pve" {
		t.Fatalf("unexpected PVE identity: %+v", got)
	}
	if len(got.Guests) != 2 || got.Guests[0].ID != 100 || got.Guests[0].Type != "qemu" || got.Guests[1].ID != 101 || got.Guests[1].Status != "stopped" {
		t.Fatalf("unexpected PVE guests: %+v", got.Guests)
	}
	if len(got.Storage) != 3 || got.Storage[0].Status != "active" || got.Storage[0].UsedPercent != 25 || got.Storage[1].Status != "inactive" || got.Storage[2].Status != "disabled" {
		t.Fatalf("unexpected PVE storage: %+v", got.Storage)
	}
}

func TestCollectPVEStatusMissingTokenIsIgnored(t *testing.T) {
	if got := collectPVEStatus(t.Context(), filepath.Join(t.TempDir(), "missing"), "http://127.0.0.1:1", ""); got != nil {
		t.Fatalf("expected nil status without token, got %+v", got)
	}
}
