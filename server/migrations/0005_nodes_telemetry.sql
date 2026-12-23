-- +goose Up
-- +goose StatementBegin
ALTER TABLE nodes ADD COLUMN IF NOT EXISTS telemetry JSONB NOT NULL DEFAULT '{}'::jsonb;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE nodes DROP COLUMN IF EXISTS telemetry;
-- +goose StatementEnd
