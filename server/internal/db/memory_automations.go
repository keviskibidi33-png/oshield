package db

import (
	"context"
	"errors"
	"sort"
	"time"
)

// CreateAutomation stores a new automation in memory.
func (ms *MemoryStore) CreateAutomation(_ context.Context, auto Automation) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if auto.ID == "" {
		return errors.New("automation ID required")
	}
	now := time.Now().UTC()
	if auto.CreatedAt.IsZero() {
		auto.CreatedAt = now
	}
	if auto.UpdatedAt.IsZero() {
		auto.UpdatedAt = now
	}
	ms.automations[auto.ID] = auto
	return nil
}

// ListAutomations returns all automations sorted by creation time.
func (ms *MemoryStore) ListAutomations(_ context.Context) ([]Automation, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	out := make([]Automation, 0, len(ms.automations))
	for _, a := range ms.automations {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// GetAutomation returns an automation by ID.
func (ms *MemoryStore) GetAutomation(_ context.Context, id string) (Automation, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	auto, ok := ms.automations[id]
	return auto, ok, nil
}

// UpdateAutomation replaces an automation by ID.
func (ms *MemoryStore) UpdateAutomation(_ context.Context, auto Automation) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if _, ok := ms.automations[auto.ID]; !ok {
		return errors.New("automation not found")
	}
	auto.UpdatedAt = time.Now().UTC()
	ms.automations[auto.ID] = auto
	return nil
}

// DeleteAutomation removes an automation and its runs.
func (ms *MemoryStore) DeleteAutomation(_ context.Context, id string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if _, ok := ms.automations[id]; !ok {
		return errors.New("automation not found")
	}
	delete(ms.automations, id)
	for runID, run := range ms.automationRuns {
		if run.AutomationID == id {
			delete(ms.automationRuns, runID)
		}
	}
	return nil
}

// ClaimDueAutomation atomically advances the next run and marks a due automation running.
func (ms *MemoryStore) ClaimDueAutomation(_ context.Context, id string, now, nextRun time.Time) (bool, error) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	auto, ok := ms.automations[id]
	if !ok || !auto.Enabled || auto.NextRunAt == nil || auto.NextRunAt.After(now) {
		return false, nil
	}
	next := nextRun.UTC()
	auto.NextRunAt = &next
	auto.LastStatus = "running"
	auto.LastError = ""
	auto.UpdatedAt = time.Now().UTC()
	ms.automations[id] = auto
	return true, nil
}

// UpdateAutomationRunState updates scheduling and last-run metadata.
func (ms *MemoryStore) UpdateAutomationRunState(_ context.Context, id string, nextRun, lastRun *time.Time, status, errMsg string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	auto, ok := ms.automations[id]
	if !ok {
		return errors.New("automation not found")
	}
	if nextRun != nil {
		next := nextRun.UTC()
		auto.NextRunAt = &next
	}
	if lastRun != nil {
		last := lastRun.UTC()
		auto.LastRunAt = &last
	}
	if status != "" {
		auto.LastStatus = status
	}
	auto.LastError = errMsg
	auto.UpdatedAt = time.Now().UTC()
	ms.automations[id] = auto
	return nil
}

// CreateAutomationRun stores a new run record.
func (ms *MemoryStore) CreateAutomationRun(_ context.Context, run AutomationRun) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if run.ID == "" {
		return errors.New("run ID required")
	}
	if run.CreatedAt.IsZero() {
		run.CreatedAt = time.Now().UTC()
	}
	ms.automationRuns[run.ID] = run
	return nil
}

// UpdateAutomationRun updates an existing run record.
func (ms *MemoryStore) UpdateAutomationRun(_ context.Context, run AutomationRun) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if _, ok := ms.automationRuns[run.ID]; !ok {
		return errors.New("run not found")
	}
	ms.automationRuns[run.ID] = run
	return nil
}

// ListAutomationRuns returns runs for an automation ordered newest first.
func (ms *MemoryStore) ListAutomationRuns(_ context.Context, automationID string, limit int) ([]AutomationRun, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var out []AutomationRun
	for _, run := range ms.automationRuns {
		if run.AutomationID == automationID {
			out = append(out, run)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// GetAutomationRun returns a run by ID.
func (ms *MemoryStore) GetAutomationRun(_ context.Context, id string) (AutomationRun, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	run, ok := ms.automationRuns[id]
	return run, ok, nil
}
