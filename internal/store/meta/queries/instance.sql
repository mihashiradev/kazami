-- name: GetInstance :one
SELECT * FROM instance WHERE id = 1;

-- name: SetInstanceKey :exec
UPDATE instance SET key_check = ?, key_id = ?, updated_at = ?, version = version + 1 WHERE id = 1;

-- name: SetSetupCode :exec
UPDATE instance SET setup_code_hash = ?, setup_code_expires_at = ?, updated_at = ? WHERE id = 1;

-- name: MarkConfigured :execrows
UPDATE instance
SET configured_at = ?, default_tz = ?, setup_code_hash = NULL, setup_code_expires_at = NULL,
    updated_at = ?, version = version + 1
WHERE id = 1 AND configured_at IS NULL;

-- name: CreateSetupToken :exec
INSERT INTO setup_tokens (token_hash, expires_at) VALUES (?, ?);

-- name: GetSetupToken :one
SELECT expires_at FROM setup_tokens WHERE token_hash = ? AND expires_at > sqlc.arg(now);

-- name: DeleteSetupTokens :exec
DELETE FROM setup_tokens;

-- name: ListRetiredKeys :many
SELECT * FROM retired_keys ORDER BY retired_at DESC;

-- name: AddRetiredKey :exec
INSERT INTO retired_keys (key_id, token_key, retired_at) VALUES (?, ?, ?);

-- name: DeleteAllSessions :exec
DELETE FROM sessions;

-- name: DeleteAllMFAChallenges :exec
DELETE FROM mfa_challenges;

-- name: DeleteAllPasswordResets :exec
DELETE FROM password_resets;

-- name: UpsertBackupSettings :exec
INSERT INTO backup_settings (id, enabled, timezone, provider, config, secret, secret_last4, secret_set_at, updated_at)
VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?);
