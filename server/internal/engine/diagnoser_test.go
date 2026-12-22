package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ozyshield/ozyshield-shared/catalog"
)

func testNodeAllowlist() catalog.NodeAllowlist {
	return catalog.NodeAllowlist{
		Version:            1,
		Mode:               "dry_run",
		NodeID:             "vm100",
		Containers:         []string{"^supabase-auth-.*$"},
		SystemdUnits:       []string{"docker", "tailscaled"},
		JournalVacuumSizes: []string{"200M", "500M", "1G"},
		AllowedVMIDs:       []string{"100"},
	}
}

func TestDiagnoserValidatesAndClampsAIProposal(t *testing.T) {
	var upstreamResp string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{"content": upstreamResp}},
			},
		})
	}))
	defer srv.Close()

	d := &OpenAICompatDiagnoser{
		baseURL:    srv.URL,
		apiKey:     "test-key",
		model:      "test-model",
		httpClient: srv.Client(),
		fallback:   HeuristicDiagnoser{},
	}

	// 1. Valid catalog action + matching allowlist -> allowed
	upstreamResp = `{"cause":"Postgres connection lost","evidence":["connection refused"],"confidence":0.9,"action_id":"docker.restart","params":{"container":"supabase-auth-xyz"}}`
	got, err := d.Diagnose(context.Background(), IncidentContext{
		NodeID:    "vm100",
		Kind:      "docker_unhealthy",
		Resource:  "supabase-auth-xyz",
		LogLine:   "connection refused",
		Allowlist: testNodeAllowlist(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ManualOnly || got.ActionID == nil || *got.ActionID != "docker.restart" {
		t.Fatalf("expected valid docker.restart proposal, got %+v", got)
	}
	if len(got.Plan) == 0 {
		t.Fatalf("expected fallback remediation plan when AI omits plan, got %+v", got)
	}

	// 2. Invented action_id -> clamped to manual_only
	upstreamResp = `{"cause":"Need root shell","evidence":["err"],"confidence":0.9,"action_id":"shell.exec","params":{"cmd":"rm -rf /"}}`
	got, err = d.Diagnose(context.Background(), IncidentContext{
		NodeID:    "vm100",
		Kind:      "docker_unhealthy",
		Resource:  "supabase-auth-xyz",
		LogLine:   "err",
		Allowlist: testNodeAllowlist(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.ManualOnly || got.ActionID != nil {
		t.Fatalf("expected invented action to be clamped to manual_only, got %+v", got)
	}

	// 3. Malicious parameter -> clamped to manual_only
	upstreamResp = `{"cause":"Restart","evidence":["err"],"confidence":0.8,"action_id":"docker.restart","params":{"container":"supabase-auth-xyz; id"}}`
	got, _ = d.Diagnose(context.Background(), IncidentContext{
		NodeID:    "vm100",
		Allowlist: testNodeAllowlist(),
	})
	if !got.ManualOnly || got.ActionID != nil {
		t.Fatalf("expected malicious param to be clamped, got %+v", got)
	}
}

func TestHeuristicFallback(t *testing.T) {
	h := HeuristicDiagnoser{}
	got, err := h.Diagnose(context.Background(), IncidentContext{
		NodeID:    "vm100",
		Kind:      "docker_down",
		Resource:  "supabase-auth-1",
		LogLine:   "Exited (1)",
		Allowlist: testNodeAllowlist(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ManualOnly || got.ActionID == nil || *got.ActionID != "docker.start" {
		t.Fatalf("expected heuristic docker.start, got %+v", got)
	}
}

func TestAutoFetchModelsFromProvider(t *testing.T) {
	var usedModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"data": []map[string]string{
					{"id": "opencode/big-pickle"},
					{"id": "opencode/deepseek-chat"},
				},
			})
			return
		}
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		usedModel = req.Model
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{"content": `{"cause":"ok","evidence":["e1"],"confidence":0.9,"action_id":"docker.image_prune","params":{}}`}},
			},
		})
	}))
	defer srv.Close()

	d := &OpenAICompatDiagnoser{
		baseURL:    srv.URL,
		apiKey:     "test-key",
		model:      "", // auto-fetch from /models
		httpClient: srv.Client(),
		fallback:   HeuristicDiagnoser{},
	}

	got, err := d.Diagnose(context.Background(), IncidentContext{
		NodeID:    "vm100",
		Allowlist: testNodeAllowlist(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if usedModel != "opencode/deepseek-chat" {
		t.Fatalf("expected auto-selected model opencode/deepseek-chat, got %q", usedModel)
	}
	if got.ActionID == nil || *got.ActionID != "docker.image_prune" {
		t.Fatalf("unexpected diagnosis: %+v", got)
	}
}
