-- Checks of sites and other addresses, and public pages with their states.

-- +goose Up
CREATE TABLE checks (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    -- NULL means a check without a project.
    project_id TEXT,
    name       TEXT NOT NULL,
    -- The hub checks the kind and the options itself.
    kind       TEXT NOT NULL,
    target     TEXT NOT NULL,
    options    TEXT NOT NULL,
    interval_s INTEGER NOT NULL,
    -- Whose agent asks, NULL for the hub itself.
    host_id    TEXT,
    paused_at  INTEGER,
    -- The last result. The state is up, down or empty if there has been none.
    state      TEXT NOT NULL DEFAULT '',
    since      INTEGER,
    last_at    INTEGER,
    took_us    INTEGER NOT NULL DEFAULT 0,
    code       TEXT NOT NULL DEFAULT '',
    detail     TEXT NOT NULL DEFAULT '',
    status     INTEGER NOT NULL DEFAULT 0,
    cert_from  INTEGER,
    cert_to    INTEGER,
    created_by TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    version_n  INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (org_id, id),
    UNIQUE (org_id, name),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id)
) STRICT;
CREATE INDEX checks_by_host ON checks (org_id, host_id);

-- Days live longer than metrics: a status page shows three months.
CREATE TABLE check_days (
    org_id   TEXT NOT NULL,
    check_id TEXT NOT NULL,
    -- 2026-12-26 by the clock of the organization.
    day      TEXT NOT NULL,
    good     INTEGER NOT NULL,
    total    INTEGER NOT NULL,
    -- Of the good ones.
    took_us  INTEGER NOT NULL,
    PRIMARY KEY (org_id, check_id, day),
    FOREIGN KEY (org_id, check_id) REFERENCES checks (org_id, id) ON DELETE CASCADE
) STRICT;

CREATE TABLE check_incidents (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    org_id     TEXT NOT NULL,
    check_id   TEXT NOT NULL,
    started_at INTEGER NOT NULL,
    ended_at   INTEGER,
    code       TEXT NOT NULL,
    detail     TEXT NOT NULL,
    FOREIGN KEY (org_id, check_id) REFERENCES checks (org_id, id) ON DELETE CASCADE
) STRICT;
CREATE INDEX check_incidents_by_check ON check_incidents (org_id, check_id, started_at);

CREATE TABLE status_pages (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    -- The address of the page, one for the whole hub.
    slug       TEXT NOT NULL UNIQUE,
    title      TEXT NOT NULL,
    text       TEXT NOT NULL,
    enabled    INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    version_n  INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (org_id, id)
) STRICT;

CREATE TABLE status_page_checks (
    org_id   TEXT NOT NULL,
    page_id  TEXT NOT NULL,
    check_id TEXT NOT NULL,
    position INTEGER NOT NULL,
    -- What visitors read: the own name of a check may tell too much.
    name     TEXT NOT NULL,
    PRIMARY KEY (org_id, page_id, check_id),
    FOREIGN KEY (org_id, page_id) REFERENCES status_pages (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, check_id) REFERENCES checks (org_id, id) ON DELETE CASCADE
) STRICT;

-- on or off: whether the agent checks addresses for the hub. Empty if it is too old.
ALTER TABLE hosts ADD COLUMN checks TEXT NOT NULL DEFAULT '';
-- Whether the organization has got the ready rules for checks.
ALTER TABLE orgs ADD COLUMN checks_ready INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE orgs DROP COLUMN checks_ready;
ALTER TABLE hosts DROP COLUMN checks;
DROP TABLE status_page_checks;
DROP TABLE status_pages;
DROP TABLE check_incidents;
DROP TABLE check_days;
DROP TABLE checks;
