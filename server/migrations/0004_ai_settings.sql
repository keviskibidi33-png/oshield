-- +goose Up
CREATE TABLE IF NOT EXISTS ai_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    provider TEXT NOT NULL DEFAULT 'heuristic',
    base_url TEXT NOT NULL DEFAULT '',
    api_key_enc BYTEA,
    api_key_masked TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS ai_settings;
