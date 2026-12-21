-- name: CreateAPIToken :exec
INSERT INTO api_tokens (id, org_id, name, scope, prefix, token_hash, key_id, created_by, created_at, expires_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListAPITokens :many
SELECT sqlc.embed(api_tokens), users.name AS creator_name FROM api_tokens
JOIN users ON users.id = api_tokens.created_by
WHERE api_tokens.org_id = ? AND api_tokens.revoked_at IS NULL
ORDER BY api_tokens.id DESC;

-- name: GetAPIToken :one
SELECT * FROM api_tokens WHERE org_id = ? AND id = ? AND revoked_at IS NULL;

-- name: GetAPITokenByHash :one
SELECT * FROM api_tokens
-- The slice goes last: it grows into several placeholders and would shift the numbers of the next ones.
WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > sqlc.arg(now)) AND token_hash IN (sqlc.slice(hashes));

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = ?, last_used_ip = ? WHERE id = ?;

-- name: RevokeAPIToken :execrows
UPDATE api_tokens SET revoked_at = ? WHERE org_id = ? AND id = ? AND revoked_at IS NULL;

-- name: RevokeUserAPITokens :exec
UPDATE api_tokens SET revoked_at = sqlc.arg(now) WHERE org_id = sqlc.arg(org_id) AND created_by = sqlc.arg(user_id) AND revoked_at IS NULL;

-- name: CountAPITokens :one
SELECT count(*) FROM api_tokens WHERE org_id = ? AND revoked_at IS NULL;
