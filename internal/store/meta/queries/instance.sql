-- name: GetInstance :one
SELECT * FROM instance WHERE id = 1;

-- name: SetInstanceKey :exec
UPDATE instance SET key_check = ?, key_id = ?, updated_at = ?, version = version + 1 WHERE id = 1;

-- name: SetSetupCode :exec
UPDATE instance SET setup_code_hash = ?, setup_code_expires_at = ?, updated_at = ? WHERE id = 1;

-- name: MarkConfigured :execrows
UPDATE instance
SET configured_at = ?, default_tz = ?, traces = ?, checks = ?, clusters = ?, setup_code_hash = NULL, setup_code_expires_at = NULL,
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

-- name: GetBackupSettings :one
SELECT * FROM backup_settings WHERE id = 1;

-- name: UpdateBackupSettings :exec
UPDATE backup_settings
SET enabled = ?, schedule = ?, time = ?, timezone = ?, keep = ?, contents = ?, traces = ?, provider = ?, config = ?, secret = ?, secret_last4 = ?,
    secret_set_at = ?, last_test = ?, updated_at = ?, version = version + 1
WHERE id = 1;

-- name: SetBackupTest :exec
UPDATE backup_settings SET last_test = ? WHERE id = 1;

-- name: AddBackup :exec
INSERT INTO backups (id, started_at, started_by, attempt, contents, state) VALUES (?, ?, ?, ?, ?, 'running');

-- name: FinishBackup :exec
UPDATE backups SET finished_at = ?, state = ?, error = ?, name = ?, bytes = ?, uploaded = ? WHERE id = ?;

-- name: ListBackups :many
SELECT * FROM backups ORDER BY started_at DESC LIMIT ?;

-- name: StopBackups :exec
-- Those that were running when the hub stopped.
UPDATE backups SET finished_at = ?, state = 'failed', error = ? WHERE state = 'running';

-- name: DeleteOldBackups :exec
DELETE FROM backups WHERE started_at < ?;

-- name: FirstOrg :one
-- Its owners take care of the hub itself.
SELECT id FROM orgs WHERE state = 'active' ORDER BY created_at, id LIMIT 1;

-- name: ListOwnersOf :many
SELECT * FROM users
WHERE status = 'active' AND id IN (SELECT user_id FROM org_members WHERE org_id = ? AND role_id = 'owner' AND org_members.status = 'active')
ORDER BY created_at, id;

-- name: LastBackup :one
-- By state, whoever started it.
SELECT * FROM backups WHERE state = ? ORDER BY started_at DESC LIMIT 1;

-- name: SetModules :exec
UPDATE instance SET traces = ?, checks = ?, clusters = ?, updated_at = ?, version = version + 1 WHERE id = 1;

-- name: SetInstanceUID :exec
UPDATE instance SET uid = ? WHERE id = 1;

-- name: ListAllStores :many
-- What a backup of the data consists of.
SELECT orgs.id AS org_id, orgs.slug, projects.store_id, projects.id AS project_id, projects.name
FROM projects JOIN orgs ON orgs.id = projects.org_id
WHERE orgs.state = 'active'
ORDER BY orgs.created_at, orgs.id, projects.created_at, projects.id;

-- name: ListOrgSlugs :many
SELECT id, slug FROM orgs WHERE state = 'active' ORDER BY created_at, id;
