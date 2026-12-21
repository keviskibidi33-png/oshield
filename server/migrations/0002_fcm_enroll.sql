-- +goose Up
-- +goose StatementBegin
ALTER TABLE actions ADD COLUMN IF NOT EXISTS payload_b64 TEXT NOT NULL DEFAULT '';
ALTER TABLE actions ADD COLUMN IF NOT EXISTS sig_b64 TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS device_enroll_tokens (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS fcm_tokens (
    token      TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_id  TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_fcm_tokens_user ON fcm_tokens(user_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS fcm_tokens;
DROP TABLE IF EXISTS device_enroll_tokens;
ALTER TABLE actions DROP COLUMN IF EXISTS sig_b64;
ALTER TABLE actions DROP COLUMN IF EXISTS payload_b64;
-- +goose StatementEnd
