-- +goose Up
CREATE TABLE instance (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    configured_at INTEGER,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    version       INTEGER NOT NULL DEFAULT 1
) STRICT;

INSERT INTO instance (id, created_at, updated_at)
VALUES (1, unixepoch() * 1000, unixepoch() * 1000);
