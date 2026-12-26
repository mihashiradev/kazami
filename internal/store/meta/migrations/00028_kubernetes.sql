-- Kubernetes: one more kind of clusters, and pods in the list of containers.

-- +goose Up
-- The pod that the container is in now, empty outside of Kubernetes.
ALTER TABLE containers ADD COLUMN pod TEXT NOT NULL DEFAULT '';

-- The hub checks the kind itself. Events go first: they are deleted together with their cluster.
CREATE TABLE cluster_events_old AS SELECT * FROM cluster_events;
DROP TABLE cluster_events;
CREATE TABLE clusters_new (
    org_id      TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id          TEXT NOT NULL,
    kind        TEXT NOT NULL,
    -- What the cluster calls itself.
    uid         TEXT NOT NULL,
    -- The label cluster of its metrics.
    name        TEXT NOT NULL,
    -- The project of the host or of the key that tells about the cluster.
    project_id  TEXT,
    -- The host that tells about the cluster now, empty in Kubernetes: its agent belongs to no host.
    speaker     TEXT NOT NULL,
    version     TEXT NOT NULL DEFAULT '',
    problem     TEXT NOT NULL DEFAULT '',
    state       TEXT NOT NULL,
    created_at  INTEGER NOT NULL,
    reported_at INTEGER NOT NULL,
    -- The time of the newest warning of the cluster that is among the logs.
    notes_at    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (org_id, id),
    UNIQUE (org_id, kind, uid),
    UNIQUE (org_id, name)
) STRICT;
INSERT INTO clusters_new SELECT org_id, id, kind, uid, name, project_id, speaker, version, problem, state, created_at, reported_at, 0 FROM clusters;
DROP TABLE clusters;
ALTER TABLE clusters_new RENAME TO clusters;
CREATE TABLE cluster_events (
    org_id     TEXT NOT NULL,
    cluster_id TEXT NOT NULL,
    at         INTEGER NOT NULL,
    kind       TEXT NOT NULL,
    subject    TEXT NOT NULL,
    detail     TEXT NOT NULL,
    FOREIGN KEY (org_id, cluster_id) REFERENCES clusters (org_id, id) ON DELETE CASCADE
) STRICT;
INSERT INTO cluster_events SELECT org_id, cluster_id, at, kind, subject, detail FROM cluster_events_old ORDER BY at;
DROP TABLE cluster_events_old;
CREATE INDEX cluster_events_at ON cluster_events (org_id, cluster_id, at);

-- +goose Down
DELETE FROM clusters WHERE kind <> 'swarm';
ALTER TABLE clusters DROP COLUMN notes_at;
ALTER TABLE containers DROP COLUMN pod;
