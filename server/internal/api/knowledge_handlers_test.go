package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunbooksEndpointsRequireAuthAndReturnDocs(t *testing.T) {
	mux, _, _ := newTestServer(t, false)
	unauth := httptest.NewRecorder()
	mux.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, "/v1/runbooks", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d", unauth.Code)
	}

	tok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")
	req := httptest.NewRequest(http.MethodGet, "/v1/runbooks", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list runbooks status %d: %s", rec.Code, rec.Body.String())
	}
	if !containsString(rec.Body.String(), `"slug":"proxmox"`) {
		t.Fatalf("expected proxmox runbook in list: %s", rec.Body.String())
	}

	docReq := httptest.NewRequest(http.MethodGet, "/v1/runbooks/docker", nil)
	docReq.Header.Set("Authorization", "Bearer "+tok)
	docRec := httptest.NewRecorder()
	mux.ServeHTTP(docRec, docReq)
	if docRec.Code != http.StatusOK || !containsString(docRec.Body.String(), "https://docs.docker.com/") {
		t.Fatalf("unexpected runbook response %d: %s", docRec.Code, docRec.Body.String())
	}
}

func containsString(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}
