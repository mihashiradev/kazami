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
