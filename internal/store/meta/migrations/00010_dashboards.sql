-- +goose Up
-- 0: the organization is older than dashboards and has not got the starter ones yet.
ALTER TABLE orgs ADD COLUMN dashboards_ready INTEGER NOT NULL DEFAULT 0;

CREATE TABLE dashboards (
    org_id      TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id          TEXT NOT NULL,
    -- NULL means that everybody in the organization who may see dashboards sees it.
    project_id  TEXT,
    title       TEXT NOT NULL,
    description TEXT NOT NULL,
    tags        TEXT NOT NULL CHECK (json_valid(tags)),
    icon        TEXT NOT NULL,
    color       TEXT NOT NULL,
    variables   TEXT NOT NULL CHECK (json_valid(variables)),
    widgets     TEXT NOT NULL CHECK (json_valid(widgets)),
    created_by  TEXT NOT NULL,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    version     INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;

CREATE INDEX dashboards_by_project ON dashboards (org_id, project_id);

CREATE TABLE dashboard_favorites (
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    org_id       TEXT NOT NULL,
    dashboard_id TEXT NOT NULL,
    PRIMARY KEY (user_id, org_id, dashboard_id),
    FOREIGN KEY (org_id, dashboard_id) REFERENCES dashboards (org_id, id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;

CREATE INDEX dashboard_favorites_by_dashboard ON dashboard_favorites (org_id, dashboard_id);

-- +goose Down
DROP TABLE dashboard_favorites;
DROP TABLE dashboards;
ALTER TABLE orgs DROP COLUMN dashboards_ready;
