-- +goose Up
-- The key that signs messages to browsers. Subscriptions work only with the key they were made with.
ALTER TABLE instance ADD COLUMN push_key BLOB;

-- Browsers and phones where people get alerts.
CREATE TABLE push_devices (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- SHA-256 of the address. A browser finds itself by it.
    endpoint_hash TEXT NOT NULL UNIQUE,
    subscription  BLOB NOT NULL,
    -- Signing a device out takes its messages away. A session that has just expired does not.
    session_id    TEXT NOT NULL,
    device        TEXT NOT NULL,
    created_at    INTEGER NOT NULL,
    last_at       INTEGER,
    last_error    TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX push_devices_user ON push_devices (user_id);

-- +goose Down
DROP TABLE push_devices;
ALTER TABLE instance DROP COLUMN push_key;
