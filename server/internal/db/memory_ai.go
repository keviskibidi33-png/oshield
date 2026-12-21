package db

import (
	"context"
	"time"
)

// GetAISettings returns the singleton AI settings record from memory if configured.
func (ms *MemoryStore) GetAISettings(_ context.Context) (AISettingsRecord, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	if ms.aiSettings == nil {
		return AISettingsRecord{}, false, nil
	}
	rec := *ms.aiSettings
	if rec.APIKeyEnc != nil {
		cp := make([]byte, len(rec.APIKeyEnc))
		copy(cp, rec.APIKeyEnc)
		rec.APIKeyEnc = cp
	}
	return rec, true, nil
}

// UpsertAISettings stores or updates the singleton AI settings record in memory.
func (ms *MemoryStore) UpsertAISettings(_ context.Context, rec AISettingsRecord) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = time.Now().UTC()
	}
	cp := rec
	if rec.APIKeyEnc != nil {
		cp.APIKeyEnc = make([]byte, len(rec.APIKeyEnc))
		copy(cp.APIKeyEnc, rec.APIKeyEnc)
	}
	ms.aiSettings = &cp
	return nil
}
