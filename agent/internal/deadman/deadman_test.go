package deadman

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeadmanTriggersAfter4FailuresAndSkipsStopping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	alerts := 0
	s := NewSwitch(srv.URL, "100", "", "")
	s.cmdRunner = func(_ context.Context, name string, args ...string) ([]byte, error) {
		return []byte("status: stopped"), nil
	}
	s.isStoppingFn = func(_ context.Context) bool { return false }
	s.sendFCMFn = func(_ context.Context, eventType, node string) error {
		alerts++
		return nil
	}

	for i := 0; i < 3; i++ {
		s.CheckOnce(context.Background())
	}
	if alerts != 0 {
		t.Fatalf("expected 0 alerts before 4 failures, got %d", alerts)
	}

	s.CheckOnce(context.Background())
	if alerts != 1 {
		t.Fatalf("expected 1 alert at 4th failure, got %d", alerts)
	}
	if len(s.RecentAlerts()) != 1 {
		t.Fatalf("expected 1 recent alert recorded")
	}

	// If pve is stopping, deadman must not trigger
	alerts2 := 0
	s2 := NewSwitch(srv.URL, "100", "", "")
	s2.isStoppingFn = func(_ context.Context) bool { return true }
	s2.sendFCMFn = func(_ context.Context, _, _ string) error {
		alerts2++
		return nil
	}
	for i := 0; i < 5; i++ {
		s2.CheckOnce(context.Background())
	}
	if alerts2 != 0 {
		t.Fatalf("expected 0 alerts when host is stopping, got %d", alerts2)
	}
}
