-- +goose Up
-- +goose StatementBegin
ALTER TABLE incidents
    ADD COLUMN IF NOT EXISTS occurrences INT NOT NULL DEFAULT 1;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE incidents
    DROP COLUMN IF EXISTS occurrences;
-- +goose StatementEnd
