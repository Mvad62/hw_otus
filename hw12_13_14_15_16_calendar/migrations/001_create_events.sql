-- +goose Up
CREATE TABLE IF NOT EXISTS events (
    id            TEXT PRIMARY KEY,
    title         TEXT        NOT NULL,
    description   TEXT,
    start_time    TIMESTAMPTZ NOT NULL,
    duration      INTERVAL    NOT NULL,
    user_id       TEXT        NOT NULL,
    notify_before INTERVAL
);

CREATE INDEX IF NOT EXISTS idx_events_user_time ON events (user_id, start_time);

-- +goose Down
DROP INDEX IF EXISTS idx_events_user_time;
DROP TABLE IF EXISTS events;
