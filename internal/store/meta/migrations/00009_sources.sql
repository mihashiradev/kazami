-- Programs that send data to the hub, and targets that the hub reads itself.

-- +goose Up
-- 1: syslog from addresses that no source has goes to the organization as an unknown source.
ALTER TABLE orgs ADD COLUMN syslog_unknown INTEGER NOT NULL DEFAULT 1;

CREATE TABLE sources (
    org_id      TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id          TEXT NOT NULL,
    -- NULL means that the source is unknown: its data belongs to the organization but to no project.
    project_id  TEXT,
    kind        TEXT NOT NULL CHECK (kind IN ('otlp', 'remote_write', 'scrape', 'syslog')),
    -- How the hub recognizes the data of the source, see ingest.Identity.
    identity    TEXT NOT NULL,
    name        TEXT NOT NULL,
    tags        TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(tags)),
    ingest_key  TEXT,
    transport   TEXT NOT NULL DEFAULT '',
    addr        TEXT NOT NULL DEFAULT '',
    version     TEXT NOT NULL DEFAULT '',
    resource    TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(resource)),
    -- Syslog: networks of the senders, like ["10.0.4.0/24"].
    senders     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(senders)),
    signals     INTEGER NOT NULL DEFAULT 0, -- 1 metrics, 2 logs
    rules       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(rules)),
    paused_at   INTEGER,
    rejected_at INTEGER,
    first_seen  INTEGER,
    last_seen   INTEGER,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    version_n   INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (org_id, id),
    UNIQUE (org_id, kind, identity),
    -- No action on delete: a project is deleted only after its sources are unbound.
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id)
) STRICT, WITHOUT ROWID;

-- Where and how the hub reads a scrape source.
CREATE TABLE scrape_targets (
    org_id       TEXT NOT NULL,
    source_id    TEXT NOT NULL,
    url          TEXT NOT NULL,
    interval_s   INTEGER NOT NULL CHECK (interval_s IN (15, 30, 60)),
    timeout_s    INTEGER NOT NULL,
    auth         TEXT NOT NULL DEFAULT 'none' CHECK (auth IN ('none', 'basic', 'bearer')),
    username     TEXT NOT NULL DEFAULT '',
    secret       BLOB,
    secret_last4 TEXT NOT NULL DEFAULT '',
    last_at      INTEGER,
    last_ms      INTEGER NOT NULL DEFAULT 0,
    last_samples INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (org_id, source_id),
    FOREIGN KEY (org_id, source_id) REFERENCES sources (org_id, id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;

-- +goose Down
DROP TABLE scrape_targets;
DROP TABLE sources;
ALTER TABLE orgs DROP COLUMN syslog_unknown;
