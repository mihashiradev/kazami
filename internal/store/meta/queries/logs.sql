-- name: ListLogPatterns :many
SELECT * FROM log_patterns WHERE org_id = ? ORDER BY name, type, created_at, id;

-- name: GetLogPattern :one
SELECT * FROM log_patterns WHERE org_id = ? AND id = ?;

-- name: CreateLogPattern :exec
INSERT INTO log_patterns (org_id, id, project_id, type, name, pattern, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateLogPattern :exec
UPDATE log_patterns SET pattern = ? WHERE org_id = ? AND id = ?;

-- name: DeleteLogPattern :exec
DELETE FROM log_patterns WHERE org_id = ? AND id = ?;

-- name: ListLogQueries :many
SELECT * FROM log_queries WHERE org_id = ? ORDER BY name, created_at, id;

-- name: GetLogQuery :one
SELECT * FROM log_queries WHERE org_id = ? AND id = ?;

-- name: CreateLogQuery :exec
INSERT INTO log_queries (org_id, id, user_id, project_id, name, choice, view, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateLogQuery :exec
UPDATE log_queries SET user_id = ?, project_id = ?, name = ?, choice = ?, view = ?, updated_at = ? WHERE org_id = ? AND id = ?;

-- name: DeleteLogQuery :exec
DELETE FROM log_queries WHERE org_id = ? AND id = ?;

-- name: ListLogMetrics :many
SELECT * FROM log_metrics WHERE org_id = ? ORDER BY name, created_at, id;

-- name: ListOrgsWithLogMetrics :many
SELECT DISTINCT org_id FROM log_metrics;

-- name: GetLogMetric :one
SELECT * FROM log_metrics WHERE org_id = ? AND id = ?;

-- name: CreateLogMetric :exec
INSERT INTO log_metrics (org_id, id, project_id, name, choice, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: DeleteLogMetric :exec
DELETE FROM log_metrics WHERE org_id = ? AND id = ?;
