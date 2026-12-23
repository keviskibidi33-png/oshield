package coolify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListApplicationsSanitizesAndFiltersDeleted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/applications" || r.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]interface{}{
			{"uuid": "app1", "name": " Ozydb\x00 ", "status": "exited:unhealthy", "build_pack": "dockercompose", "updated_at": "2026-12-23T22:44:38Z", "container_present": false, "deleted_at": nil},
			{"uuid": "app2", "name": "Deleted", "status": "running:healthy", "deleted_at": "2026-12-01T00:00:00Z"},
			{"uuid": "", "name": "invalid"},
		})
	}))
	defer srv.Close()

	client := NewClient(srv.URL+"/", "test-token")
	apps, err := client.ListApplications(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 || apps[0].UUID != "app1" || apps[0].Name != "Ozydb" || apps[0].Status != "exited:unhealthy" {
		t.Fatalf("unexpected apps: %+v", apps)
	}
}

func TestListApplicationsErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL, "x").ListApplications(t.Context()); err == nil {
		t.Fatal("expected error on 401")
	}
	if _, err := NewClient("", "").ListApplications(t.Context()); err == nil {
		t.Fatal("expected error when not configured")
	}
}
