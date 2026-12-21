-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS users (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    email               TEXT NOT NULL UNIQUE,
    password_hash       TEXT NOT NULL,
    role                TEXT NOT NULL CHECK (role IN ('owner', 'member')),
    totp_secret         TEXT NOT NULL DEFAULT '',
    totp_pending_secret TEXT NOT NULL DEFAULT '',
    totp_enabled        BOOLEAN NOT NULL DEFAULT FALSE,
    avatar              TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user ON refresh_tokens(user_id);

CREATE TABLE IF NOT EXISTS nodes (
    node_id       TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    os            TEXT NOT NULL DEFAULT '',
    platform      TEXT NOT NULL DEFAULT '',
    cpu_count     INT NOT NULL DEFAULT 0,
    services      JSONB NOT NULL DEFAULT '{}'::jsonb,
    allowlist     JSONB NOT NULL DEFAULT '{}'::jsonb,
    agent_version TEXT NOT NULL DEFAULT '',
    mode          TEXT NOT NULL DEFAULT 'dry_run',
    last_seen     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS node_tokens (
    token_hash TEXT PRIMARY KEY,
    node_id    TEXT NOT NULL UNIQUE,
    label      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS incidents (
    id            TEXT PRIMARY KEY,
    node_id       TEXT NOT NULL REFERENCES nodes(node_id) ON DELETE CASCADE,
    fingerprint   TEXT NOT NULL DEFAULT '',
    kind          TEXT NOT NULL DEFAULT 'log',
    resource      TEXT NOT NULL DEFAULT '',
    log_line      TEXT NOT NULL,
    context_logs  TEXT NOT NULL DEFAULT '',
    service       TEXT NOT NULL DEFAULT 'system',
    diagnosis     TEXT NOT NULL DEFAULT '',
    remediation   JSONB NOT NULL DEFAULT '[]'::jsonb,
    diagnosis_obj JSONB,
    status        TEXT NOT NULL DEFAULT 'open',
    attempt_count INT NOT NULL DEFAULT 0,
    assigned_team TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_incidents_node_status ON incidents(node_id, status);
CREATE INDEX IF NOT EXISTS idx_incidents_fingerprint ON incidents(fingerprint);
CREATE INDEX IF NOT EXISTS idx_incidents_created ON incidents(created_at DESC);

CREATE TABLE IF NOT EXISTS devices (
    id             TEXT PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    public_key_pem TEXT NOT NULL,
    fingerprint    TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at     TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS actions (
    id             TEXT PRIMARY KEY,
    incident_id    TEXT NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    node_id        TEXT NOT NULL REFERENCES nodes(node_id) ON DELETE CASCADE,
    action_id      TEXT NOT NULL,
    params         JSONB NOT NULL DEFAULT '{}'::jsonb,
    risk           TEXT NOT NULL,
    self_impacting BOOLEAN NOT NULL DEFAULT FALSE,
    status         TEXT NOT NULL DEFAULT 'awaiting_approval',
    exit_code      INT,
    output         TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at     TIMESTAMPTZ NOT NULL,
    completed_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_actions_node_status ON actions(node_id, status);

CREATE TABLE IF NOT EXISTS approvals (
    id            TEXT PRIMARY KEY,
    action_id     TEXT NOT NULL REFERENCES actions(id) ON DELETE CASCADE,
    incident_id   TEXT NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    device_id     TEXT NOT NULL REFERENCES devices(id),
    user_id       TEXT NOT NULL REFERENCES users(id),
    payload_b64   TEXT NOT NULL,
    sig_b64       TEXT NOT NULL,
    nonce         TEXT NOT NULL,
    totp_verified BOOLEAN NOT NULL DEFAULT FALSE,
    decision      TEXT NOT NULL CHECK (decision IN ('approved', 'rejected')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at    TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS nonces (
    nonce      TEXT PRIMARY KEY,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS audit_log (
    seq         BIGSERIAL PRIMARY KEY,
    ts          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actor_type  TEXT NOT NULL,
    actor_id    TEXT NOT NULL,
    event       TEXT NOT NULL,
    target_type TEXT NOT NULL DEFAULT '',
    target_id   TEXT NOT NULL DEFAULT '',
    details     JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS idx_audit_log_ts ON audit_log(ts DESC);

CREATE OR REPLACE FUNCTION prevent_audit_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'audit_log is append-only';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_log_immutable ON audit_log;
CREATE TRIGGER trg_audit_log_immutable
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION prevent_audit_mutation();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS trg_audit_log_immutable ON audit_log;
DROP FUNCTION IF EXISTS prevent_audit_mutation();
DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS nonces;
DROP TABLE IF EXISTS approvals;
DROP TABLE IF EXISTS actions;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS incidents;
DROP TABLE IF EXISTS node_tokens;
DROP TABLE IF EXISTS nodes;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS users;
-- +goose StatementEnd
