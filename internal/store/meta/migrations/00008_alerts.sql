-- Rules of alerts, channels, routes and what was sent.

-- +goose Up
-- 0 means that the organization is older than alerts: the hub gives it the starter rules.
ALTER TABLE orgs ADD COLUMN alerts_ready INTEGER NOT NULL DEFAULT 0;

CREATE TABLE alert_rules (
    org_id       TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id           TEXT NOT NULL,
    -- NULL means that the rule looks at the whole organization.
    project_id   TEXT,
    name         TEXT NOT NULL,
    query        TEXT NOT NULL,
    op           TEXT NOT NULL CHECK (op IN ('', '>', '>=', '<', '<=', '==', '!=')),
    threshold    REAL NOT NULL DEFAULT 0,
    for_ms       INTEGER NOT NULL,
    severity     TEXT NOT NULL CHECK (severity IN ('critical', 'warning', 'info')),
    summary      TEXT NOT NULL,
    labels       TEXT NOT NULL CHECK (json_valid(labels)),
    enabled      INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    created_by   TEXT NOT NULL,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    version      INTEGER NOT NULL DEFAULT 1,
    last_eval_at INTEGER,
    last_error   TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;

-- Alerts that are pending or firing. The built-in rules of the hub have no row in alert_rules.
CREATE TABLE alerts (
    org_id    TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id        TEXT NOT NULL,
    rule_id   TEXT NOT NULL,
    series    TEXT NOT NULL CHECK (json_valid(series)),
    state     TEXT NOT NULL CHECK (state IN ('pending', 'firing')),
    since     INTEGER NOT NULL,
    fired_at  INTEGER,
    value     REAL NOT NULL,
    acked_by  TEXT,
    acked_at  INTEGER,
    ack_note  TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (org_id, id)
) STRICT, WITHOUT ROWID;

CREATE TABLE alert_events (
    id         TEXT PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    at         INTEGER NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('fired', 'resolved', 'acked', 'unacked', 'silenced', 'unsilenced')),
    alert_id   TEXT NOT NULL,
    rule_id    TEXT NOT NULL,
    project_id TEXT,
    labels     TEXT NOT NULL CHECK (json_valid(labels)),
    value      REAL,
    unit       TEXT NOT NULL DEFAULT '',
    by_name    TEXT NOT NULL DEFAULT '',
    note       TEXT NOT NULL DEFAULT ''
) STRICT, WITHOUT ROWID;
CREATE INDEX alert_events_org ON alert_events (org_id, id);
CREATE INDEX alert_events_alert ON alert_events (org_id, alert_id, id);

CREATE TABLE silences (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    matchers   TEXT NOT NULL CHECK (json_valid(matchers)),
    starts_at  INTEGER NOT NULL,
    ends_at    INTEGER NOT NULL,
    comment    TEXT NOT NULL,
    author     TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, id)
) STRICT, WITHOUT ROWID;

CREATE TABLE channels (
    org_id        TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id            TEXT NOT NULL,
    type          TEXT NOT NULL,
    name          TEXT NOT NULL,
    config        TEXT NOT NULL CHECK (json_valid(config)),
    secret        BLOB,
    secret_last4  TEXT NOT NULL DEFAULT '',
    enabled       INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    send_resolved INTEGER NOT NULL CHECK (send_resolved IN (0, 1)),
    lang          TEXT NOT NULL CHECK (lang IN ('ru', 'uk', 'en')),
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    version       INTEGER NOT NULL DEFAULT 1,
    -- The last delivery that was not a test of a form.
    last_at       INTEGER,
    last_error    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (org_id, id)
) STRICT;

CREATE TABLE routes (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    -- The default route is the last one and has no conditions.
    is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
    position   INTEGER NOT NULL,
    name       TEXT NOT NULL,
    matchers   TEXT NOT NULL CHECK (json_valid(matchers)),
    channels   TEXT NOT NULL CHECK (json_valid(channels)),
    continues  INTEGER NOT NULL CHECK (continues IN (0, 1)),
    group_by   TEXT NOT NULL CHECK (json_valid(group_by)),
    wait_ms    INTEGER NOT NULL,
    repeat_ms  INTEGER NOT NULL,
    enabled    INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    version    INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (org_id, id)
) STRICT, WITHOUT ROWID;

-- What channels and people already know, saved together with the messages.
CREATE TABLE notify_state (
    org_id TEXT PRIMARY KEY REFERENCES orgs (id) ON DELETE CASCADE,
    state  TEXT NOT NULL CHECK (json_valid(state))
) STRICT, WITHOUT ROWID;

-- The queue of messages and the log of what has become of them.
CREATE TABLE deliveries (
    id         TEXT PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    at         INTEGER NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('fired', 'repeated', 'resolved', 'test')),
    -- A channel, or "user:<id>:<way>" for a personal message.
    target     TEXT NOT NULL,
    route_id   TEXT NOT NULL,
    alerts     TEXT NOT NULL CHECK (json_valid(alerts)),
    status     TEXT NOT NULL CHECK (status IN ('queued', 'ok', 'error', 'silenced', 'skipped')),
    error      TEXT NOT NULL DEFAULT '',
    latency_ms INTEGER NOT NULL DEFAULT 0,
    attempts   INTEGER NOT NULL DEFAULT 0,
    next_at    INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
CREATE INDEX deliveries_org ON deliveries (org_id, id);
CREATE INDEX deliveries_queue ON deliveries (id) WHERE status = 'queued';

-- Chats of people with the bot of an organization.
CREATE TABLE user_telegram (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    channel_id TEXT NOT NULL,
    chat_id    INTEGER NOT NULL,
    username   TEXT NOT NULL,
    linked_at  INTEGER NOT NULL,
    PRIMARY KEY (org_id, user_id),
    FOREIGN KEY (org_id, channel_id) REFERENCES channels (org_id, id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;

-- +goose Down
DROP TABLE user_telegram;
DROP TABLE deliveries;
DROP TABLE notify_state;
DROP TABLE routes;
DROP TABLE channels;
DROP TABLE silences;
DROP TABLE alert_events;
DROP TABLE alerts;
DROP TABLE alert_rules;
ALTER TABLE orgs DROP COLUMN alerts_ready;
