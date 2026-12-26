-- Clusters: Docker Swarm now, others later. The state of a cluster is one document, because its agent
-- always sends the whole of it.

-- +goose Up
ALTER TABLE instance ADD COLUMN clusters INTEGER NOT NULL DEFAULT 0 CHECK (clusters IN (0, 1));

CREATE TABLE clusters (
    org_id      TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id          TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('swarm')),
    -- What the cluster calls itself.
    uid         TEXT NOT NULL,
    -- The label cluster of its metrics.
    name        TEXT NOT NULL,
    -- The project of the host that tells about the cluster.
    project_id  TEXT,
    -- The host that tells about the cluster now.
    speaker     TEXT NOT NULL,
    version     TEXT NOT NULL DEFAULT '',
    problem     TEXT NOT NULL DEFAULT '',
    state       TEXT NOT NULL,
    created_at  INTEGER NOT NULL,
    reported_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, id),
    UNIQUE (org_id, kind, uid),
    UNIQUE (org_id, name)
) STRICT;

CREATE TABLE cluster_events (
    org_id     TEXT NOT NULL,
    cluster_id TEXT NOT NULL,
    at         INTEGER NOT NULL,
    kind       TEXT NOT NULL,
    subject    TEXT NOT NULL,
    detail     TEXT NOT NULL,
    FOREIGN KEY (org_id, cluster_id) REFERENCES clusters (org_id, id) ON DELETE CASCADE
) STRICT;
CREATE INDEX cluster_events_at ON cluster_events (org_id, cluster_id, at);

-- How the cluster calls this host, empty if it is in no cluster.
ALTER TABLE hosts ADD COLUMN node_id TEXT NOT NULL DEFAULT '';
-- What the cluster calls itself. Only managers know it.
ALTER TABLE hosts ADD COLUMN node_cluster TEXT NOT NULL DEFAULT '';
ALTER TABLE hosts ADD COLUMN cluster_id TEXT;
-- When the host has left its cluster. If it is silent after that, nobody is alarmed.
ALTER TABLE hosts ADD COLUMN left_cluster_at INTEGER;
-- The host is off the list by itself, so its agent may come back with the old key.
ALTER TABLE hosts ADD COLUMN archived INTEGER NOT NULL DEFAULT 0;
-- Whether the organization has got the ready rules for clusters.
ALTER TABLE orgs ADD COLUMN clusters_ready INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE orgs DROP COLUMN clusters_ready;
ALTER TABLE hosts DROP COLUMN archived;
ALTER TABLE hosts DROP COLUMN left_cluster_at;
ALTER TABLE hosts DROP COLUMN cluster_id;
ALTER TABLE hosts DROP COLUMN node_cluster;
ALTER TABLE hosts DROP COLUMN node_id;
DROP TABLE cluster_events;
DROP TABLE clusters;
ALTER TABLE instance DROP COLUMN clusters;
