-- name: CreateUser :exec
INSERT INTO users (id, email, name, lang, auth, password_hash, password_changed_at, current_org_id, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetUser :one
SELECT * FROM users WHERE id = ?;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = ?;

-- name: UpdateUserProfile :execrows
UPDATE users SET name = ?, title = ?, telegram = ?, lang = ?, avatar = ?, updated_at = ?, version = version + 1
WHERE id = ? AND version = ?;

-- name: SetUserPassword :exec
UPDATE users SET password_hash = ?, password_changed_at = ?, updated_at = ?, version = version + 1 WHERE id = ?;

-- name: RehashUserPassword :exec
UPDATE users SET password_hash = sqlc.arg(new_hash) WHERE id = sqlc.arg(id) AND password_hash = sqlc.arg(old_hash);

-- name: SetPendingMFA :exec
UPDATE users SET mfa_pending_secret = ?, updated_at = ? WHERE id = ?;

-- name: EnableMFA :exec
UPDATE users
SET mfa_enabled = 1, mfa_secret = ?, mfa_pending_secret = NULL, mfa_last_step = ?, recovery_hashes = ?,
    updated_at = ?, version = version + 1
WHERE id = ?;

-- name: DisableMFA :exec
UPDATE users
SET mfa_enabled = 0, mfa_secret = NULL, mfa_pending_secret = NULL, mfa_last_step = 0, recovery_hashes = '[]',
    updated_at = ?, version = version + 1
WHERE id = ?;

-- name: UseMFAStep :execrows
UPDATE users SET mfa_last_step = sqlc.arg(step) WHERE id = sqlc.arg(id) AND mfa_last_step < sqlc.arg(step);

-- name: SetRecoveryHashes :exec
UPDATE users SET recovery_hashes = ?, updated_at = ? WHERE id = ?;

-- name: SetCurrentOrg :exec
UPDATE users SET current_org_id = sqlc.narg(org_id) WHERE id = sqlc.arg(id);

-- name: ForgetCurrentOrg :exec
UPDATE users SET current_org_id = NULL WHERE id = sqlc.arg(id) AND current_org_id = sqlc.arg(org_id);

-- name: TouchUser :exec
UPDATE users SET last_seen_at = ? WHERE id = ?;

-- name: ListUserPrefs :many
SELECT key, value FROM user_prefs WHERE user_id = ? ORDER BY key;

-- name: GetUserPref :one
SELECT value FROM user_prefs WHERE user_id = ? AND key = ?;

-- name: CountUserPrefs :one
SELECT count(*) FROM user_prefs WHERE user_id = ? AND key <> sqlc.arg(except_key);

-- name: SetUserPref :exec
INSERT INTO user_prefs (user_id, key, value, updated_at) VALUES (?, ?, ?, ?)
ON CONFLICT (user_id, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at;
