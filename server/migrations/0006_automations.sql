-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS automations (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    prompt      TEXT NOT NULL,
    schedule    TEXT NOT NULL,
    timezone    TEXT NOT NULL DEFAULT 'UTC',
    scope_node_id TEXT NOT NULL DEFAULT '',
    model       TEXT NOT NULL DEFAULT 'auto',
    enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    notify_push BOOLEAN NOT NULL DEFAULT TRUE,
    notify_email BOOLEAN NOT NULL DEFAULT FALSE,
    email_to    TEXT NOT NULL DEFAULT '',
    next_run_at TIMESTAMPTZ,
    last_run_at TIMESTAMPTZ,
    last_status TEXT NOT NULL DEFAULT '',
    last_error  TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_automations_next_run ON automations(enabled, next_run_at);

CREATE TABLE IF NOT EXISTS automation_runs (
    id                TEXT PRIMARY KEY,
    automation_id     TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
    trigger           TEXT NOT NULL DEFAULT 'schedule',
    status            TEXT NOT NULL DEFAULT 'running',
    summary           TEXT NOT NULL DEFAULT '',
    report            TEXT NOT NULL DEFAULT '',
    findings          INT NOT NULL DEFAULT 0,
    critical_findings INT NOT NULL DEFAULT 0,
    error             TEXT NOT NULL DEFAULT '',
    started_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at      TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_automation_runs_auto ON automation_runs(automation_id, started_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS automation_runs;
DROP TABLE IF EXISTS automations;
-- +goose StatementEnd
