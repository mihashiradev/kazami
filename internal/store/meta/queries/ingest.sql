-- name: CreateIngestKey :exec
INSERT INTO ingest_keys (id, org_id, project_id, kind, name, prefix, token_hash, key_id, created_by, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListIngestKeys :many
SELECT sqlc.embed(ingest_keys), CAST(COALESCE(users.name, '') AS TEXT) AS creator_name FROM ingest_keys
LEFT JOIN users ON users.id = ingest_keys.created_by
WHERE ingest_keys.org_id = ?
ORDER BY ingest_keys.id DESC;

-- name: GetIngestKey :one
SELECT * FROM ingest_keys WHERE org_id = ? AND id = ?;

-- name: FindIngestKey :one
SELECT sqlc.embed(ingest_keys), projects.store_id FROM ingest_keys
JOIN orgs ON orgs.id = ingest_keys.org_id AND orgs.state = 'active'
LEFT JOIN projects ON projects.org_id = ingest_keys.org_id AND projects.id = ingest_keys.project_id
WHERE ingest_keys.revoked_at IS NULL AND ingest_keys.token_hash IN (sqlc.slice(hashes));

-- name: CountIngestKeys :one
SELECT count(*) FROM ingest_keys WHERE org_id = ? AND revoked_at IS NULL;

-- name: CountProjectIngestKeys :one
SELECT count(*) FROM ingest_keys WHERE org_id = ? AND project_id = ? AND revoked_at IS NULL;

-- name: TouchIngestKey :exec
UPDATE ingest_keys SET last_used_at = ?, last_used_ip = ? WHERE id = ?;

-- name: RevokeIngestKey :execrows
UPDATE ingest_keys SET revoked_at = ? WHERE org_id = ? AND id = ? AND revoked_at IS NULL;

-- name: DeleteIngestKey :execrows
DELETE FROM ingest_keys WHERE org_id = ? AND id = ? AND revoked_at IS NOT NULL;

-- name: UnbindIngestKeys :exec
UPDATE ingest_keys SET project_id = NULL WHERE org_id = ? AND project_id = ?;

-- name: ListMetricMetadata :many
SELECT * FROM metric_metadata WHERE org_id = ? AND store_id = ?;

-- name: SetMetricMetadata :exec
INSERT INTO metric_metadata (org_id, store_id, name, type, unit, help, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, store_id, name) DO UPDATE
SET type = excluded.type, unit = excluded.unit, help = excluded.help, updated_at = excluded.updated_at;

-- name: DeleteMetricMetadata :exec
DELETE FROM metric_metadata WHERE org_id = ? AND store_id = ?;

-- name: GetProjectRetention :one
SELECT CAST(COALESCE(projects.retention_days, org_retention.metrics_days) AS INTEGER) AS metrics_days,
       CAST(COALESCE(projects.retention_days, org_retention.logs_days) AS INTEGER) AS logs_days,
       org_retention.traces_days,
       org_retention.downsample_enabled, org_retention.downsample_after_days, org_retention.downsample_step
FROM projects
JOIN org_retention ON org_retention.org_id = projects.org_id
WHERE projects.org_id = ? AND projects.store_id = ?;
