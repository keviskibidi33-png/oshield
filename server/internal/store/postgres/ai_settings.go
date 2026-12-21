package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

// GetAISettings returns the singleton AI settings row (id = 1) if present.
func (s *Store) GetAISettings(ctx context.Context) (db.AISettingsRecord, bool, error) {
	var rec db.AISettingsRecord
	err := s.pool.QueryRow(ctx, `
		SELECT provider, base_url, api_key_enc, api_key_masked, model, updated_by, updated_at
		FROM ai_settings
		WHERE id = 1
	`).Scan(
		&rec.Provider,
		&rec.BaseURL,
		&rec.APIKeyEnc,
		&rec.APIKeyMasked,
		&rec.Model,
		&rec.UpdatedBy,
		&rec.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.AISettingsRecord{}, false, nil
		}
		return db.AISettingsRecord{}, false, err
	}
	return rec, true, nil
}

// UpsertAISettings inserts or updates the singleton AI settings row (id = 1).
func (s *Store) UpsertAISettings(ctx context.Context, rec db.AISettingsRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO ai_settings (id, provider, base_url, api_key_enc, api_key_masked, model, updated_by, updated_at)
		VALUES (1, $1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (id) DO UPDATE SET
			provider       = EXCLUDED.provider,
			base_url       = EXCLUDED.base_url,
			api_key_enc    = EXCLUDED.api_key_enc,
			api_key_masked = EXCLUDED.api_key_masked,
			model          = EXCLUDED.model,
			updated_by     = EXCLUDED.updated_by,
			updated_at     = NOW()
	`, rec.Provider, rec.BaseURL, rec.APIKeyEnc, rec.APIKeyMasked, rec.Model, rec.UpdatedBy)
	return err
}
