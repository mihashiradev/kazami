-- Services: a program and all its containers.

-- +goose Up
-- What the menu shows, the other list is on the next tab. Organizations that exist keep what they are used to.
ALTER TABLE orgs ADD COLUMN workloads TEXT NOT NULL DEFAULT 'containers' CHECK (workloads IN ('services', 'containers'));

-- Services with the same name on different hosts of a project that a person has called one program.
-- Swarm services need no row: their hosts are one by themselves.
CREATE TABLE joined_services (
    id         INTEGER PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    -- NULL for the hosts without a project.
    project_id TEXT,
    -- See agentproto.GroupOf.
    name       TEXT NOT NULL,
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE
) STRICT;
CREATE UNIQUE INDEX joined_services_name ON joined_services (org_id, COALESCE(project_id, ''), name);

-- The containers that a source of OTLP comes from: a host and a name as in scrape_targets.
ALTER TABLE sources ADD COLUMN host_id TEXT;
ALTER TABLE sources ADD COLUMN container TEXT NOT NULL DEFAULT '';
-- A person has chosen the containers, or that there are none. The hub does not change it.
ALTER TABLE sources ADD COLUMN linked INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE sources DROP COLUMN linked;
ALTER TABLE sources DROP COLUMN container;
ALTER TABLE sources DROP COLUMN host_id;
DROP TABLE joined_services;
ALTER TABLE orgs DROP COLUMN workloads;
