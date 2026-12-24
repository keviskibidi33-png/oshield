package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ozyshield/ozyshield-server/internal/db"
)

// ListActivity returns historical read-only command/login events with optional node/user/query/kind filters.
func (api *ServerAPI) ListActivity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	events, err := api.Store.ListActivityEvents(r.Context(), db.ActivityFilter{
		NodeID: strings.TrimSpace(q.Get("node_id")),
		User:   strings.TrimSpace(q.Get("user")),
		Query:  strings.TrimSpace(q.Get("q")),
		Kind:   strings.TrimSpace(q.Get("kind")),
		Limit:  limit,
	})
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list activity")
		return
	}
	if events == nil {
		events = []db.ActivityEvent{}
	}
	writeJSON(w, http.StatusOK, events)
}
