-- Machines where agents run.

-- +goose Up
CREATE TABLE hosts (
    org_id             TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    -- The agent makes the id, and the same machine may be moved to another organization.
    id                 TEXT NOT NULL,
    name               TEXT NOT NULL,
    -- What the agent calls itself. The name differs from it if another host has it already.
    hostname           TEXT NOT NULL,
    -- There is no action on delete on purpose: a project with hosts cannot be deleted.
    project_id         TEXT,
    project_hint       TEXT NOT NULL DEFAULT '',
    ingest_key_id      TEXT REFERENCES ingest_keys (id) ON DELETE SET NULL,
    os                 TEXT NOT NULL DEFAULT '',
    kernel             TEXT NOT NULL DEFAULT '',
    arch               TEXT NOT NULL DEFAULT '',
    cpu_model          TEXT NOT NULL DEFAULT '',
    cpu_cores          INTEGER NOT NULL DEFAULT 0,
    memory_bytes       INTEGER NOT NULL DEFAULT 0,
    ips                TEXT NOT NULL DEFAULT '[]',
    tags               TEXT NOT NULL DEFAULT '[]',
    agent_version      TEXT NOT NULL DEFAULT '',
    docker_version     TEXT NOT NULL DEFAULT '',
    insecure_tls       INTEGER NOT NULL DEFAULT 0,
    problems           TEXT NOT NULL DEFAULT '[]',
    containers_running INTEGER NOT NULL DEFAULT 0,
    containers_total   INTEGER NOT NULL DEFAULT 0,
    boot_at            INTEGER,
    first_seen_at      INTEGER NOT NULL,
    last_report_at     INTEGER NOT NULL,
    last_sample_at     INTEGER,
    -- A removed host comes back only with a key that is newer than this.
    removed_at         INTEGER,
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id)
) STRICT;
CREATE UNIQUE INDEX hosts_name ON hosts (org_id, name) WHERE removed_at IS NULL;
CREATE INDEX hosts_project ON hosts (org_id, project_id);
CREATE INDEX hosts_key ON hosts (ingest_key_id);
