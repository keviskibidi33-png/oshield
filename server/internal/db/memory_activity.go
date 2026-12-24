package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// ActivityEventKey builds a stable deduplication key for a node activity event.
func ActivityEventKey(nodeID string, ev ActivityEvent) string {
	raw := strings.Join([]string{
		nodeID,
		ev.OccurredAt.UTC().Format("2006-01-02T15:04:05.000000000Z"),
		ev.User, ev.TargetUser, ev.Kind, ev.Result, ev.Command, ev.TTY, ev.Workdir,
	}, "|")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// UpsertActivityEvents stores bounded historical activity events with deduplication.
func (ms *MemoryStore) UpsertActivityEvents(_ context.Context, nodeID string, events []ActivityEvent) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.activitySeen == nil {
		ms.activitySeen = make(map[string]struct{})
	}
	for i, ev := range events {
		if i >= 120 {
			break
		}
		ev.NodeID = nodeID
		key := ActivityEventKey(nodeID, ev)
		if _, exists := ms.activitySeen[key]; exists {
			continue
		}
		ms.activitySeen[key] = struct{}{}
		ms.activityEvents = append(ms.activityEvents, ev)
		if len(ms.activityEvents) > 5000 {
			ms.activityEvents = ms.activityEvents[len(ms.activityEvents)-5000:]
		}
	}
	return nil
}

// ListActivityEvents returns newest activity events matching filter.
func (ms *MemoryStore) ListActivityEvents(_ context.Context, filter ActivityFilter) ([]ActivityEvent, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	nodeID := strings.TrimSpace(filter.NodeID)
	user := strings.ToLower(strings.TrimSpace(filter.User))
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	kind := strings.ToLower(strings.TrimSpace(filter.Kind))
	var out []ActivityEvent
	for i := len(ms.activityEvents) - 1; i >= 0; i-- {
		ev := ms.activityEvents[i]
		if nodeID != "" && ev.NodeID != nodeID {
			continue
		}
		if kind != "" && ev.Kind != kind {
			continue
		}
		if user != "" && !strings.Contains(strings.ToLower(ev.User+" "+ev.TargetUser), user) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(ev.Command), query) {
			continue
		}
		out = append(out, ev)
		if len(out) >= limit {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].OccurredAt.After(out[j].OccurredAt) })
	if out == nil {
		out = []ActivityEvent{}
	}
	return out, nil
}

func activityEventID(nodeID string, ev ActivityEvent) string {
	return fmt.Sprintf("actev_%s", ActivityEventKey(nodeID, ev)[:24])
}
