package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/config"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
)

func newTestOwnerAPI(t *testing.T) (*ServerAPI, http.Handler, string) {
	t.Helper()
	store := db.NewMemoryStore()
	cfg := &config.Config{
		JWTSecret:   "test-jwt-secret-for-ai-handlers",
		DefaultRole: auth.RoleMember,
	}
	api := NewServerAPI(store, engine.NewDiagnosticsCache(), cfg)
	tok, err := api.Tokens.IssueAccessToken("owner-001", "owner@ozyshield.local", auth.RoleOwner)
	if err != nil {
		t.Fatalf("IssueAccessToken failed: %v", err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, api)
	return api, mux, tok
}

func TestAISettingsEndpoints(t *testing.T) {
	_, handler, tok := newTestOwnerAPI(t)

	// 1. GET /v1/ai/settings (initial)
	req := httptest.NewRequest(http.MethodGet, "/v1/ai/settings", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/ai/settings status = %d, want 200", rec.Code)
	}

	// 2. PUT /v1/ai/settings (invalid SSRF URL)
	badBody, _ := json.Marshal(map[string]string{
		"provider": "openai_compat",
		"base_url": "http://169.254.169.254/latest/meta-data",
		"api_key":  "sk-test-1234567890",
	})
	req = httptest.NewRequest(http.MethodPut, "/v1/ai/settings", bytes.NewReader(badBody))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT /v1/ai/settings SSRF status = %d, want 400", rec.Code)
	}

	// 3. PUT /v1/ai/settings (valid)
	goodBody, _ := json.Marshal(map[string]string{
		"provider": "openai_compat",
		"base_url": "https://opencode.ai/zen/v1",
		"api_key":  "sk-test-1234567890",
		"model":    "gpt-4o-mini",
	})
	req = httptest.NewRequest(http.MethodPut, "/v1/ai/settings", bytes.NewReader(goodBody))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /v1/ai/settings valid status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// 4. POST /v1/ai/test against mock server
	mockProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"id": "gpt-4o-mini"},
					{"id": "deepseek-v4.1-flash-free", "type": "chat", "cost": map[string]any{"text": map[string]any{"input": map[string]any{"price": 0}, "output": map[string]any{"price": 0}}}},
				},
			})
			return
		}
		if r.URL.Path == "/chat/completions" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]string{"content": "pong"}}},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mockProvider.Close()

	testBody, _ := json.Marshal(map[string]string{
		"base_url": mockProvider.URL,
		"api_key":  "sk-test-1234567890",
		"model":    "auto",
	})
	req = httptest.NewRequest(http.MethodPost, "/v1/ai/test", bytes.NewReader(testBody))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/ai/test status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	// 5. OpenAI URL with an OpenCode key must be rejected before saving/testing.
	mismatchBody, _ := json.Marshal(map[string]string{
		"provider": "openai_compat",
		"base_url": "https://api.openai.com/v1",
		"api_key":  "oc_sk_test_mismatch",
		"model":    "deepseek-v4-pro",
	})
	req = httptest.NewRequest(http.MethodPut, "/v1/ai/settings", bytes.NewReader(mismatchBody))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for OpenAI URL + OpenCode key, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRediagnoseAndSimulateCrashScenarios(t *testing.T) {
	api, handler, tok := newTestOwnerAPI(t)

	wantActions := map[string]string{
		"supabase_auth_down": "docker.start",
		"disk_critical":      "docker.image_prune",
		"postgres_lock":      "",
		"pve_vm_down":        "vm.start",
	}
	for _, scenario := range []string{"disk_critical", "supabase_auth_down", "postgres_lock", "pve_vm_down"} {
		body, _ := json.Marshal(map[string]string{"scenario": scenario})
		req := httptest.NewRequest(http.MethodPost, "/v1/simulate-crash", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("simulate-crash %s status = %d, want 200: %s", scenario, rec.Code, rec.Body.String())
		}
		var inc db.Incident
		if err := json.Unmarshal(rec.Body.Bytes(), &inc); err != nil {
			t.Fatalf("unmarshal incident: %v", err)
		}
		wantAction := wantActions[scenario]
		if wantAction != "" {
			if inc.ProposedAction == nil || *inc.ProposedAction != wantAction || inc.ManualOnly {
				t.Fatalf("simulate-crash %s expected action %q, got %+v", scenario, wantAction, inc)
			}
		} else if !inc.ManualOnly || inc.ProposedAction != nil {
			t.Fatalf("simulate-crash %s expected manual-only diagnosis, got %+v", scenario, inc)
		}

		req2 := httptest.NewRequest(http.MethodPost, "/v1/incidents/"+inc.ID+"/rediagnose", nil)
		req2.Header.Set("Authorization", "Bearer "+tok)
		rec2 := httptest.NewRecorder()
		handler.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("rediagnose %s status = %d, want 200: %s", inc.ID, rec2.Code, rec2.Body.String())
		}
		persisted, found, err := api.Store.GetIncident(t.Context(), inc.ID)
		if err != nil || !found {
			t.Fatalf("rediagnose %s did not persist incident: found=%v err=%v", scenario, found, err)
		}
		if persisted.Diagnosis == "" {
			t.Fatalf("rediagnose %s persisted empty diagnosis", scenario)
		}
		if len(persisted.Plan) == 0 {
			t.Fatalf("rediagnose %s persisted empty remediation plan", scenario)
		}
		if wantAction != "" && (persisted.ProposedAction == nil || *persisted.ProposedAction != wantAction) {
			t.Fatalf("rediagnose %s lost proposed action %q: %+v", scenario, wantAction, persisted)
		}
	}
}
