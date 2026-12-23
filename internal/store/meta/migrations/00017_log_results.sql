-- +goose Up
-- Searches and counts that people have saved. With user_id a query is seen only by its owner. Without
-- it everybody sees it who may read the project, or the whole organization if project_id is NULL.
CREATE TABLE log_queries (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    user_id    TEXT REFERENCES users (id) ON DELETE CASCADE,
    project_id TEXT,
    name       TEXT NOT NULL,
    -- JSON of telemetry.LogChoice.
    choice     TEXT NOT NULL CHECK (json_valid(choice)),
    view       TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;

CREATE INDEX log_queries_by_project ON log_queries (org_id, project_id);
CREATE INDEX log_queries_by_user ON log_queries (user_id);

-- Counts that are made while lines come in and go to the metrics of a project.
CREATE TABLE log_metrics (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    -- NULL means the data without a project.
    project_id TEXT,
    name       TEXT NOT NULL,
    choice     TEXT NOT NULL CHECK (json_valid(choice)),
    created_by TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;

CREATE INDEX log_metrics_by_project ON log_metrics (org_id, project_id);

-- A rule may also look at a count of lines. SQLite cannot change a CHECK, so the table is made anew.
CREATE TABLE alert_rules_new (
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
    kind         TEXT NOT NULL DEFAULT 'metric' CHECK (kind IN ('metric', 'log', 'count')),
    -- For rules on logs: JSON of logwatch.Cond. A count has its search and its steps in query.
    log          TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;
INSERT INTO alert_rules_new (org_id, id, project_id, name, query, op, threshold, for_ms, severity, summary, labels, enabled, created_by, created_at, updated_at, version, last_eval_at, last_error, kind, log)
SELECT org_id, id, project_id, name, query, op, threshold, for_ms, severity, summary, labels, enabled, created_by, created_at, updated_at, version, last_eval_at, last_error, kind, log FROM alert_rules;
DROP TABLE alert_rules;
ALTER TABLE alert_rules_new RENAME TO alert_rules;

-- +goose Down
-- The wider CHECK stays: older versions never write the new kind.
DELETE FROM alerts WHERE rule_id IN (SELECT id FROM alert_rules WHERE kind = 'count');
DELETE FROM alert_rules WHERE kind = 'count';
DROP TABLE log_metrics;
DROP TABLE log_queries;
