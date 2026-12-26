-- name: ListHostContainers :many
SELECT * FROM containers WHERE org_id = ? AND host_id = ?;

-- name: ListContainers :many
SELECT * FROM containers WHERE org_id = ? AND (removed_at IS NULL OR removed_at > ?) ORDER BY name;

-- name: GetContainer :one
SELECT * FROM containers WHERE org_id = ? AND host_id = ? AND name = ?;

-- name: PutContainer :exec
INSERT OR REPLACE INTO containers (
    org_id, host_id, name, docker_id, image, image_id, compose_project, compose_service, state, health, exit_code, oom_killed, stopped,
    last_line, restart_count, restart_policy, ports, networks, memory_limit, started_at, finished_at, first_seen_at, removed_at, swarm, locked, type, pod
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: RemoveContainer :exec
UPDATE containers SET removed_at = ? WHERE org_id = ? AND host_id = ? AND name = ?;

-- name: DeleteOldContainers :exec
DELETE FROM containers WHERE removed_at < ?;

-- name: AddContainerEvent :exec
INSERT INTO container_events (org_id, host_id, name, at, kind, times, exit_code, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListContainerEvents :many
SELECT * FROM container_events WHERE org_id = ? AND host_id = ? AND name = ? ORDER BY id DESC LIMIT ?;

-- name: CountRestarts :many
SELECT host_id, name, CAST(sum(times) AS INTEGER) AS total, CAST(sum(CASE WHEN at >= sqlc.arg(recent) THEN times ELSE 0 END) AS INTEGER) AS recent
FROM container_events
WHERE org_id = sqlc.arg(org_id) AND kind = 'restart' AND at >= sqlc.arg(since)
GROUP BY host_id, name;

-- name: DeleteOldContainerEvents :exec
DELETE FROM container_events WHERE at < ?;
