-- +goose Up
-- Old points of organizations that exist already stay as they are until somebody turns it on.
UPDATE org_retention SET downsample_enabled = 0;

-- Two hubs may keep their backups in one bucket.
ALTER TABLE instance ADD COLUMN uid TEXT NOT NULL DEFAULT '';
UPDATE instance SET uid = lower(hex(randomblob(8)));

ALTER TABLE backup_settings ADD COLUMN contents TEXT NOT NULL DEFAULT 'all' CHECK (contents IN ('all', 'no_logs', 'settings'));

CREATE TABLE backups (
    id          TEXT PRIMARY KEY,
    started_at  INTEGER NOT NULL,
    finished_at INTEGER,
    -- NULL means that nobody started it: it was time.
    started_by  TEXT,
    attempt     INTEGER NOT NULL DEFAULT 1,
    contents    TEXT NOT NULL,
    state       TEXT NOT NULL CHECK (state IN ('running', 'ok', 'failed')),
    error       TEXT CHECK (error IS NULL OR json_valid(error)),
    -- Name of the backup in the storage, for the restore command.
    name        TEXT NOT NULL DEFAULT '',
    bytes       INTEGER NOT NULL DEFAULT 0,
    uploaded    INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX backups_by_time ON backups (started_at);

-- +goose Down
DROP TABLE backups;
ALTER TABLE backup_settings DROP COLUMN contents;
ALTER TABLE instance DROP COLUMN uid;
