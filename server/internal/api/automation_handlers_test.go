package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAutomationCRUDAndManualReadOnlyRun(t *testing.T) {
	mux, _, _ := newTestServer(t, false)
	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	payload := `{
		"name":"Auditoría diaria",
		"prompt":"Revisa el estado de los nodos y genera un informe.",
		"schedule":"30 12 * * *",
		"timezone":"America/Lima",
		"notify_push":true,
		"notify_email":false,
		"enabled":true
	}`
	req := httptest.NewRequest(http.MethodPost, "/v1/automations", bytes.NewBufferString(payload))
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create automation status %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID         string     `json:"id"`
		NextRunAt  *time.Time `json:"next_run_at"`
		Enabled    bool       `json:"enabled"`
		LastStatus string     `json:"last_status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.NextRunAt == nil || !created.Enabled || created.LastStatus != "idle" {
		t.Fatalf("unexpected automation: %+v", created)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/v1/automations", nil)
	listReq.Header.Set("Authorization", "Bearer "+ownerTok)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !containsString(listRec.Body.String(), created.ID) {
		t.Fatalf("unexpected list response %d: %s", listRec.Code, listRec.Body.String())
	}

	update := `{"name":"Auditoría diaria 2","prompt":"Revisa Docker y Proxmox.","schedule":"0 8 * * *","timezone":"America/Lima","enabled":false,"notify_push":true}`
	updReq := httptest.NewRequest(http.MethodPut, "/v1/automations/"+created.ID, bytes.NewBufferString(update))
	updReq.Header.Set("Authorization", "Bearer "+ownerTok)
	updRec := httptest.NewRecorder()
	mux.ServeHTTP(updRec, updReq)
	if updRec.Code != http.StatusOK {
		t.Fatalf("update status %d: %s", updRec.Code, updRec.Body.String())
	}
	var updated struct {
		Name      string     `json:"name"`
		Enabled   bool       `json:"enabled"`
		NextRunAt *time.Time `json:"next_run_at"`
	}
	_ = json.Unmarshal(updRec.Body.Bytes(), &updated)
	if updated.Name != "Auditoría diaria 2" || updated.Enabled || updated.NextRunAt != nil {
		t.Fatalf("unexpected updated automation: %+v", updated)
	}

	runReq := httptest.NewRequest(http.MethodPost, "/v1/automations/"+created.ID+"/run", nil)
	runReq.Header.Set("Authorization", "Bearer "+ownerTok)
	runRec := httptest.NewRecorder()
	mux.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusAccepted {
		t.Fatalf("run status %d: %s", runRec.Code, runRec.Body.String())
	}

	var runs []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Report string `json:"report"`
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		runsReq := httptest.NewRequest(http.MethodGet, "/v1/automations/"+created.ID+"/runs", nil)
		runsReq.Header.Set("Authorization", "Bearer "+ownerTok)
		runsRec := httptest.NewRecorder()
		mux.ServeHTTP(runsRec, runsReq)
		if runsRec.Code == http.StatusOK {
			_ = json.Unmarshal(runsRec.Body.Bytes(), &runs)
			if len(runs) > 0 && runs[0].Status != "running" {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
	if len(runs) == 0 || runs[0].Status != "completed" || runs[0].Report == "" {
		t.Fatalf("expected completed automation run with report, got %+v", runs)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/v1/automations/"+created.ID, nil)
	delReq.Header.Set("Authorization", "Bearer "+ownerTok)
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete status %d: %s", delRec.Code, delRec.Body.String())
	}
}

func TestAutomationValidationAndAuth(t *testing.T) {
	mux, _, _ := newTestServer(t, false)
	unauth := httptest.NewRecorder()
	mux.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/v1/automations", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauth.Code)
	}
	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")
	bad := httptest.NewRequest(http.MethodPost, "/v1/automations", bytes.NewBufferString(`{"name":"x","prompt":"y","schedule":"bad cron","timezone":"America/Lima"}`))
	bad.Header.Set("Authorization", "Bearer "+ownerTok)
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, bad)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid schedule, got %d: %s", badRec.Code, badRec.Body.String())
	}
}
