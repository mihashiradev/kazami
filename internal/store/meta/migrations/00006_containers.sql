-- State of hosts, and their containers.

-- +goose Up
-- The hub decides who is online, so that a restart of the hub does not turn all hosts off.
ALTER TABLE hosts ADD COLUMN online INTEGER NOT NULL DEFAULT 1;
ALTER TABLE hosts ADD COLUMN status_since INTEGER NOT NULL DEFAULT 0;
-- A person has chosen the project, so the key of the agent does not decide any more.
ALTER TABLE hosts ADD COLUMN project_chosen INTEGER NOT NULL DEFAULT 0;
UPDATE hosts SET status_since = last_report_at;

-- Old names of hosts: links keep working after a host is renamed.
CREATE TABLE host_aliases (
    org_id     TEXT NOT NULL,
    name       TEXT NOT NULL,
    host_id    TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, name),
    FOREIGN KEY (org_id, host_id) REFERENCES hosts (org_id, id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX host_aliases_host ON host_aliases (org_id, host_id);

CREATE TABLE containers (
    org_id          TEXT NOT NULL,
    host_id         TEXT NOT NULL,
    -- A container that is made anew keeps its name and its page.
    name            TEXT NOT NULL,
    docker_id       TEXT NOT NULL,
    image           TEXT NOT NULL,
    image_id        TEXT NOT NULL,
    compose_project TEXT NOT NULL,
    compose_service TEXT NOT NULL,
    state           TEXT NOT NULL,
    health          TEXT NOT NULL,
    exit_code       INTEGER NOT NULL,
    oom_killed      INTEGER NOT NULL,
    stopped         INTEGER NOT NULL,
    last_line       TEXT NOT NULL,
    restart_count   INTEGER NOT NULL,
    restart_policy  TEXT NOT NULL,
    ports           TEXT NOT NULL,
    networks        TEXT NOT NULL,
    memory_limit    INTEGER NOT NULL,
    started_at      INTEGER,
    finished_at     INTEGER,
    first_seen_at   INTEGER NOT NULL,
    removed_at      INTEGER,
    PRIMARY KEY (org_id, host_id, name),
    FOREIGN KEY (org_id, host_id) REFERENCES hosts (org_id, id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;

CREATE TABLE container_events (
    id        INTEGER PRIMARY KEY,
    org_id    TEXT NOT NULL,
    host_id   TEXT NOT NULL,
    name      TEXT NOT NULL,
    at        INTEGER NOT NULL,
    kind      TEXT NOT NULL CHECK (kind IN ('create', 'start', 'die', 'stop', 'restart', 'oom', 'health', 'remove')),
    -- How many times it has happened between two reports.
    times     INTEGER NOT NULL,
    exit_code INTEGER NOT NULL,
    detail    TEXT NOT NULL,
    FOREIGN KEY (org_id, host_id) REFERENCES hosts (org_id, id) ON DELETE CASCADE
) STRICT;
CREATE INDEX container_events_name ON container_events (org_id, host_id, name, at);
CREATE INDEX container_events_kind ON container_events (org_id, kind, at);
CREATE INDEX container_events_at ON container_events (at);
