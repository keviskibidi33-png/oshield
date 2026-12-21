package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestDynamicDiagnoserReloadAndStatus(t *testing.T) {
	dd := NewDynamicDiagnoser()
	dd.Reload("heuristic", "", "", "")

	st := dd.Status()
	if st.Provider != "heuristic" || st.Active {
		t.Fatalf("expected heuristic inactive status, got %+v", st)
	}

	models, err := dd.ListModels(context.Background())
	if err != nil || len(models) != 0 {
		t.Fatalf("expected nil models for heuristic, got %v, err=%v", models, err)
	}

	diag, err := dd.Diagnose(context.Background(), IncidentContext{
		NodeID:  "vm100",
		Kind:    "container_down",
		LogLine: "container down",
	})
	if err != nil {
		t.Fatalf("Diagnose failed: %v", err)
	}
	if diag.Cause == "" {
		t.Fatal("expected non-empty diagnosis cause")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{{"id": "gpt-4o-mini"}},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	dd.Reload("openai_compat", srv.URL, "sk-test-12345678", "gpt-4o-mini")
	st = dd.Status()
	if st.Provider != "openai_compat" || !st.Active || st.Model != "gpt-4o-mini" {
		t.Fatalf("unexpected status after reload: %+v", st)
	}

	models, err = dd.ListModels(context.Background())
	if err != nil || len(models) != 1 || models[0] != "gpt-4o-mini" {
		t.Fatalf("expected [gpt-4o-mini], got %v, err=%v", models, err)
	}
}

func TestDynamicDiagnoserConcurrent(t *testing.T) {
	dd := NewDynamicDiagnoser()
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				dd.Reload("heuristic", "", "", "")
			} else {
				dd.Reload("openai_compat", "https://opencode.ai/zen/v1", "sk-test", "auto")
			}
			_ = dd.Status()
		}(i)
	}
	wg.Wait()
}
