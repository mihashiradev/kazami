-- +goose Up
-- How to read fields from the lines of a container or a service: <ip> - "<method> <path>" <status>.
CREATE TABLE log_patterns (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    -- NULL means the data without a project.
    project_id TEXT,
    type       TEXT NOT NULL CHECK (type IN ('container', 'system', 'service')),
    name       TEXT NOT NULL,
    pattern    TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;

CREATE INDEX log_patterns_by_project ON log_patterns (org_id, project_id);

-- +goose Down
DROP TABLE log_patterns;
