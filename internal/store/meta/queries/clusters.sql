-- name: FindCluster :one
SELECT * FROM clusters WHERE org_id = ? AND kind = ? AND uid = ?;

-- name: GetCluster :one
SELECT * FROM clusters WHERE org_id = ? AND id = ?;

-- name: ListClusters :many
SELECT * FROM clusters WHERE org_id = ? ORDER BY name;

-- name: ListAllClusters :many
SELECT * FROM clusters ORDER BY org_id, name;

-- name: CreateCluster :exec
INSERT INTO clusters (org_id, id, kind, uid, name, project_id, speaker, version, problem, state, created_at, reported_at, notes_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: PutClusterState :exec
UPDATE clusters SET project_id = ?, speaker = ?, version = ?, problem = ?, state = ?, reported_at = ?, notes_at = ? WHERE org_id = ? AND id = ?;

-- name: SetClusterNotes :exec
UPDATE clusters SET notes_at = ? WHERE org_id = ? AND id = ?;

-- name: RenameCluster :exec
UPDATE clusters SET name = ? WHERE org_id = ? AND id = ?;

-- name: DeleteCluster :exec
DELETE FROM clusters WHERE org_id = ? AND id = ?;

-- name: AddClusterEvent :exec
INSERT INTO cluster_events (org_id, cluster_id, at, kind, subject, detail) VALUES (?, ?, ?, ?, ?, ?);

-- name: ListClusterEvents :many
SELECT * FROM cluster_events WHERE org_id = ? AND cluster_id = ? ORDER BY at DESC, rowid DESC LIMIT ?;

-- name: DeleteOldClusterEvents :exec
DELETE FROM cluster_events WHERE at < ?;

-- name: ListClusterHosts :many
-- Those that are in the cluster, and those that the cluster may know.
SELECT * FROM hosts WHERE org_id = ? AND removed_at IS NULL AND (cluster_id = ? OR node_id <> '');

-- name: SetHostCluster :exec
UPDATE hosts SET cluster_id = ?, left_cluster_at = ? WHERE org_id = ? AND id = ?;

-- name: ArchiveHost :exec
UPDATE hosts SET removed_at = ?, archived = 1, cluster_id = NULL, left_cluster_at = NULL, node_id = '', node_cluster = '' WHERE org_id = ? AND id = ?;

-- name: ForgetClusters :exec
-- Clusters are turned off: agents do not tell about them any more. Those of Kubernetes do: the names of
-- their services and metrics depend on it.
UPDATE hosts SET node_id = '', node_cluster = '', cluster_id = NULL, left_cluster_at = NULL
WHERE cluster_id IS NULL OR NOT EXISTS (SELECT 1 FROM clusters WHERE clusters.org_id = hosts.org_id AND clusters.id = hosts.cluster_id AND clusters.kind = 'kubernetes');
