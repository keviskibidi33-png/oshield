package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/oauth2"
)

func TestFCMNotifierSendsMinimalPayload(t *testing.T) {
	var gotAuth string
	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := &FCMNotifier{
		projectID:   "ozyshield-geofal",
		endpoint:    srv.URL,
		tokenSource: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "fcm-oauth-tok"}),
		httpClient:  srv.Client(),
	}

	if err := n.SendEvent(context.Background(), []string{"dev-fcm-1"}, "incident", "inc_123"); err != nil {
		t.Fatalf("SendEvent failed: %v", err)
	}
	if gotAuth != "Bearer fcm-oauth-tok" {
		t.Fatalf("unexpected auth header: %q", gotAuth)
	}
	msg := gotBody["message"].(map[string]interface{})
	data := msg["data"].(map[string]interface{})
	if data["type"] != "incident" || data["id"] != "inc_123" || len(data) != 2 {
		t.Fatalf("expected minimal {type,id} payload, got %+v", data)
	}
}
