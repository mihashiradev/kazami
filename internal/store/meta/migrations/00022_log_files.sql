-- Agents read files with logs.

-- +goose Up
-- What to read: a list of {"path", "name"}, people choose it in the UI.
ALTER TABLE hosts ADD COLUMN log_files TEXT NOT NULL DEFAULT '[]';
-- What the agent tells about it: whether it may, where, what it reads and what it has found.
ALTER TABLE hosts ADD COLUMN log_access TEXT NOT NULL DEFAULT '{}';

-- Files are one more type of sources. The hub checks the type itself.
CREATE TABLE log_patterns_new (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    -- NULL means the data without a project.
    project_id TEXT,
    type       TEXT NOT NULL,
    name       TEXT NOT NULL,
    pattern    TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;
INSERT INTO log_patterns_new SELECT org_id, id, project_id, type, name, pattern, created_by, created_at FROM log_patterns;
DROP TABLE log_patterns;
ALTER TABLE log_patterns_new RENAME TO log_patterns;
CREATE INDEX log_patterns_by_project ON log_patterns (org_id, project_id);

-- +goose Down
DELETE FROM log_patterns WHERE type = 'file';
ALTER TABLE hosts DROP COLUMN log_access;
ALTER TABLE hosts DROP COLUMN log_files;
