-- Keys of programs that send data, and descriptions of the metrics they send.

-- +goose Up
CREATE TABLE ingest_keys (
    id           TEXT PRIMARY KEY,
    org_id       TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    -- NULL means that the data belongs to the organization but to no project. There is no action
    -- on delete on purpose: a project is deleted only after its keys are unbound.
    project_id   TEXT,
    kind         TEXT NOT NULL DEFAULT 'source' CHECK (kind IN ('agent', 'source')),
    name         TEXT NOT NULL,
    prefix       TEXT NOT NULL,
    token_hash   BLOB NOT NULL UNIQUE,
    key_id       INTEGER NOT NULL,
    created_by   TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER,
    last_used_ip TEXT NOT NULL DEFAULT '',
    revoked_at   INTEGER,
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id)
) STRICT;
CREATE INDEX ingest_keys_org ON ingest_keys (org_id, project_id);

CREATE TABLE metric_metadata (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    store_id   TEXT NOT NULL,
    name       TEXT NOT NULL,
    type       TEXT NOT NULL,
    unit       TEXT NOT NULL,
    help       TEXT NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, store_id, name)
) STRICT, WITHOUT ROWID;
