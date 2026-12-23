package telemetry

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCollectDockerStatusInventory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/containers/json" || r.URL.Query().Get("all") != "1" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]interface{}{
			{
				"Names": []string{"/ozymem-server"}, "Image": "ozymem-server:latest", "State": "running", "Status": "Up 2 hours (healthy)",
				"Labels": map[string]string{
					"com.docker.compose.project": "ozymem-partnet",
					"com.docker.compose.service": "server",
					"coolify.resourceName":       "ozymem-app",
					"coolify.projectName":        "programas",
					"coolify.serviceName":        "ozymem",
				},
				"Ports": []map[string]interface{}{
					{"PrivatePort": 80, "PublicPort": 8080, "Type": "tcp"},
					{"PrivatePort": 443, "Type": "tcp"},
				},
			},
			{
				"Names": []string{"/ozymem-memgraph"}, "Image": "memgraph/memgraph:latest", "State": "running", "Status": "Up 2 hours",
				"Labels": map[string]string{"com.docker.compose.project": "ozymem-partnet", "com.docker.compose.service": "memgraph"},
			},
			{
				"Names": []string{"/standalone"}, "Image": "nginx:latest", "State": "exited", "Status": "Exited (0) 3 days ago",
			},
			{
				"Names": []string{}, "Image": "invalid", "State": "running",
			},
		})
	}))
	defer srv.Close()

	got := collectDockerStatus(t.Context(), srv.URL)
	if got == nil {
		t.Fatal("expected docker status")
	}
	if len(got.Projects) != 1 || got.Projects[0] != "ozymem-partnet" {
		t.Fatalf("unexpected projects: %+v", got.Projects)
	}
	if len(got.Containers) != 3 {
		t.Fatalf("expected 3 valid containers, got %+v", got.Containers)
	}
	byName := make(map[string]DockerContainer, len(got.Containers))
	for _, c := range got.Containers {
		byName[c.Name] = c
	}
	if got.Containers[0].Name != "standalone" || got.Containers[1].Name != "ozymem-memgraph" || got.Containers[2].Name != "ozymem-server" {
		t.Fatalf("expected containers sorted by project/name, got %+v", got.Containers)
	}
	server := byName["ozymem-server"]
	if server.Health != "healthy" || server.Service != "server" || server.Project != "ozymem-partnet" {
		t.Fatalf("unexpected server container: %+v", server)
	}
	if len(server.Ports) != 2 || server.Ports[0] != "443/tcp" || server.Ports[1] != "8080->80/tcp" {
		t.Fatalf("unexpected server ports: %+v", server.Ports)
	}
	if server.CoolifyResource != "ozymem-app" || server.CoolifyProject != "programas" || server.CoolifyService != "ozymem" {
		t.Fatalf("unexpected coolify labels: %+v", server)
	}
	if memgraph := byName["ozymem-memgraph"]; memgraph.Project != "ozymem-partnet" || memgraph.Service != "memgraph" {
		t.Fatalf("unexpected memgraph container: %+v", memgraph)
	}
	if standalone := byName["standalone"]; standalone.State != "exited" || standalone.Project != "" {
		t.Fatalf("unexpected standalone container: %+v", standalone)
	}
}

func TestCollectDockerStatusInvalidProxy(t *testing.T) {
	if got := collectDockerStatus(t.Context(), "http://127.0.0.1:1"); got != nil {
		t.Fatalf("expected nil on unreachable proxy, got %+v", got)
	}
}
