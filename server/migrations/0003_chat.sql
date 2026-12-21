-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS chat_sessions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_chat_sessions_user ON chat_sessions(user_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS chat_messages (
    id              TEXT PRIMARY KEY,
    session_id      TEXT NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    role            TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    content         TEXT NOT NULL,
    health_status   TEXT NOT NULL DEFAULT '',
    preventive_tips JSONB NOT NULL DEFAULT '[]'::jsonb,
    model           TEXT NOT NULL DEFAULT '',
    snapshot_meta   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_chat_messages_session ON chat_messages(session_id, created_at ASC);

CREATE TABLE IF NOT EXISTS chat_proposals (
    id             TEXT PRIMARY KEY,
    message_id     TEXT NOT NULL REFERENCES chat_messages(id) ON DELETE CASCADE,
    node_id        TEXT NOT NULL REFERENCES nodes(node_id) ON DELETE CASCADE,
    incident_id    TEXT REFERENCES incidents(id) ON DELETE SET NULL,
    action_id      TEXT NOT NULL,
    params         JSONB NOT NULL DEFAULT '{}'::jsonb,
    risk           TEXT NOT NULL,
    self_impacting BOOLEAN NOT NULL DEFAULT FALSE,
    rationale      TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed', 'materialized', 'dismissed')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_chat_proposals_msg ON chat_proposals(message_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS chat_proposals;
DROP TABLE IF EXISTS chat_messages;
DROP TABLE IF EXISTS chat_sessions;
-- +goose StatementEnd
