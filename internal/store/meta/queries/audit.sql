-- name: AddAudit :exec
INSERT INTO audit_log (id, org_id, at, actor_kind, actor_id, actor_name, ip, action, target_kind, target_id, target_name, params, diff)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListAudit :many
SELECT * FROM audit_log
WHERE org_id = sqlc.arg(org_id)
  AND id < sqlc.arg(before_id)
  AND (CAST(sqlc.arg(actor) AS TEXT) = '' OR actor_id = sqlc.arg(actor))
  AND (CAST(sqlc.arg(action) AS TEXT) = '' OR action = sqlc.arg(action))
  AND at >= sqlc.arg(from_ms) AND at < sqlc.arg(to_ms)
ORDER BY id DESC LIMIT sqlc.arg(max_rows);

-- name: DeleteOldAudit :execrows
DELETE FROM audit_log
WHERE at < sqlc.arg(now) - 86400000 * (SELECT audit_days FROM security_settings WHERE security_settings.org_id = audit_log.org_id);
