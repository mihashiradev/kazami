-- Types of programs: Postgres, MySQL, Redis and nginx are read by the agent itself.

-- +goose Up
-- What to read if it is not an address with metrics, see agentproto.Types. The url then tells the
-- address and the database.
ALTER TABLE scrape_targets ADD COLUMN type TEXT NOT NULL DEFAULT '';
ALTER TABLE scrape_targets ADD COLUMN tls INTEGER NOT NULL DEFAULT 0;
-- Name of a file with the password on the host, for people who do not want to keep it here.
ALTER TABLE scrape_targets ADD COLUMN secret_file TEXT NOT NULL DEFAULT '';
-- What the agent of the host can read, separated by commas. Empty if it is too old for that.
ALTER TABLE hosts ADD COLUMN programs TEXT NOT NULL DEFAULT '';
-- The label kazami.type.
ALTER TABLE containers ADD COLUMN type TEXT NOT NULL DEFAULT '';

-- What a person has said that a service is, if the image and the label tell something else.
CREATE TABLE service_types (
    id         INTEGER PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    -- NULL for the hosts without a project.
    project_id TEXT,
    -- See agentproto.GroupOf.
    name       TEXT NOT NULL,
    -- 'none' is a program without a type.
    type       TEXT NOT NULL,
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;
CREATE UNIQUE INDEX service_types_name ON service_types (org_id, COALESCE(project_id, ''), name);

-- The rule comes from the description of a type, like postgres/down: there is one for a project.
ALTER TABLE alert_rules ADD COLUMN template TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX alert_rules_template ON alert_rules (org_id, COALESCE(project_id, ''), template) WHERE template <> '';

-- +goose Down
DROP INDEX alert_rules_template;
ALTER TABLE alert_rules DROP COLUMN template;
DROP TABLE service_types;
ALTER TABLE containers DROP COLUMN type;
ALTER TABLE hosts DROP COLUMN programs;
ALTER TABLE scrape_targets DROP COLUMN secret_file;
ALTER TABLE scrape_targets DROP COLUMN tls;
ALTER TABLE scrape_targets DROP COLUMN type;
