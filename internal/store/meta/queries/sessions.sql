-- name: CreateSession :exec
INSERT INTO sessions (id, user_id, token_hash, key_id, method, remember, created_at, last_seen_at, expires_at, ip, user_agent, device, sso_org)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetSessionByHash :one
SELECT * FROM sessions WHERE token_hash = ?;

-- name: ListSessions :many
SELECT * FROM sessions WHERE user_id = ? AND expires_at > sqlc.arg(now) ORDER BY last_seen_at DESC;

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = ?, ip = ? WHERE id = ?;

-- name: DeleteSession :execrows
DELETE FROM sessions WHERE id = ? AND user_id = ?;

-- name: DeleteOtherSessions :execrows
DELETE FROM sessions WHERE user_id = ? AND id <> sqlc.arg(keep_id);

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: CreateMFAChallenge :exec
INSERT INTO mfa_challenges (token_hash, user_id, remember, expires_at) VALUES (?, ?, ?, ?);

-- name: TryMFAChallenge :one
-- Counts the attempt before the code is checked, so parallel guesses cannot exceed the limit.
UPDATE mfa_challenges SET attempts = attempts + 1
WHERE token_hash = ? AND expires_at > sqlc.arg(now) AND attempts < sqlc.arg(max_attempts)
RETURNING *;

-- name: DeleteMFAChallenge :execrows
DELETE FROM mfa_challenges WHERE token_hash = ?;

-- name: CreatePasswordReset :exec
INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES (?, ?, ?);

-- name: GetPasswordReset :one
SELECT * FROM password_resets WHERE token_hash = ? AND expires_at > sqlc.arg(now);

-- name: DeleteUserPasswordResets :execrows
DELETE FROM password_resets WHERE user_id = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= sqlc.arg(now);

-- name: DeleteExpiredMFAChallenges :exec
DELETE FROM mfa_challenges WHERE expires_at <= sqlc.arg(now);

-- name: DeleteExpiredPasswordResets :exec
DELETE FROM password_resets WHERE expires_at <= sqlc.arg(now);

-- name: DeleteExpiredSetupTokens :exec
DELETE FROM setup_tokens WHERE expires_at <= sqlc.arg(now);

-- name: DeleteUserMFAChallenges :exec
DELETE FROM mfa_challenges WHERE user_id = ?;
