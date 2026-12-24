-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS node_activity_events (
    event_key   TEXT NOT NULL,
    node_id     TEXT NOT NULL REFERENCES nodes(node_id) ON DELETE CASCADE,
    occurred_at TIMESTAMPTZ NOT NULL,
    user_name   TEXT NOT NULL DEFAULT '',
    target_user TEXT NOT NULL DEFAULT '',
    command     TEXT NOT NULL DEFAULT '',
    kind        TEXT NOT NULL DEFAULT 'log',
    result      TEXT NOT NULL DEFAULT '',
    source      TEXT NOT NULL DEFAULT '',
    tty         TEXT NOT NULL DEFAULT '',
    workdir     TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (node_id, event_key)
);
CREATE INDEX IF NOT EXISTS idx_node_activity_occurred ON node_activity_events(occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_node_activity_node_occurred ON node_activity_events(node_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_node_activity_user ON node_activity_events(user_name);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS node_activity_events;
-- +goose StatementEnd
