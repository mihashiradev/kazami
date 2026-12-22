-- name: GetAISettings :one
SELECT * FROM ai_settings WHERE org_id = ?;

-- name: UpdateAISettings :exec
UPDATE ai_settings
SET enabled = ?, model_provider = ?, model_id = ?, fast_provider = ?, fast_model_id = ?, send_logs = ?, mask_secrets = ?, send_ips = ?,
    monthly_usd = ?, per_user_daily = ?, updated_at = ?, version = version + 1
WHERE org_id = ?;

-- name: ListAIProviders :many
SELECT p.*, COALESCE(u.name, '') AS added_by_name
FROM ai_providers AS p LEFT JOIN users AS u ON u.id = p.added_by
WHERE p.org_id = ?;

-- name: GetAIProvider :one
SELECT * FROM ai_providers WHERE org_id = ? AND provider = ?;

-- name: SaveAIProvider :exec
INSERT INTO ai_providers (id, org_id, provider, base_url, api_key, api_key_last4, api_key_set_at, added_by, updated_at, checked_at, error)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, provider) DO UPDATE
SET base_url = excluded.base_url, api_key = excluded.api_key, api_key_last4 = excluded.api_key_last4, api_key_set_at = excluded.api_key_set_at,
    added_by = excluded.added_by, updated_at = excluded.updated_at, checked_at = excluded.checked_at, error = excluded.error,
    version = version + 1;

-- name: SetAIProviderCheck :exec
-- A result about an old key is of no use.
UPDATE ai_providers SET checked_at = ?, error = ? WHERE id = ? AND version = ?;

-- name: DeleteAIProvider :execrows
DELETE FROM ai_providers WHERE org_id = ? AND provider = ?;

-- name: CreateAIChat :exec
INSERT INTO ai_chats (id, org_id, user_id, title, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: ListAIChats :many
SELECT * FROM ai_chats WHERE org_id = ? AND user_id = ? ORDER BY updated_at DESC, id DESC LIMIT ?;

-- name: GetAIChat :one
SELECT * FROM ai_chats WHERE id = ? AND org_id = ? AND user_id = ?;

-- name: RenameAIChat :execrows
UPDATE ai_chats SET title = ? WHERE id = ? AND org_id = ? AND user_id = ?;

-- name: SetAIChatTitle :exec
-- Only a title that nobody has changed meanwhile.
UPDATE ai_chats SET title = sqlc.arg(title) WHERE id = sqlc.arg(id) AND title = sqlc.arg(old);

-- name: TouchAIChat :exec
UPDATE ai_chats SET updated_at = ? WHERE id = ?;

-- name: DeleteAIChat :execrows
DELETE FROM ai_chats WHERE id = ? AND org_id = ? AND user_id = ?;

-- name: DeleteOldAIChats :exec
DELETE FROM ai_chats WHERE updated_at < ?;

-- name: ListAIMessages :many
SELECT * FROM ai_messages WHERE chat_id = ? ORDER BY id;

-- name: AddAIMessage :exec
INSERT INTO ai_messages (id, chat_id, role, status, text, model, created_at, finished_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: FinishAIMessage :exec
UPDATE ai_messages
SET status = ?, text = ?, reasoning = ?, steps = ?, blocks = ?, model = ?, usage = ?, error = ?, finished_at = ?
WHERE id = ?;

-- name: InterruptAIMessages :exec
-- Answers that a stopped hub has left unfinished.
UPDATE ai_messages SET status = 'error', error = ?, finished_at = ? WHERE status = 'running';

-- name: AddAIRequest :exec
INSERT INTO ai_usage (org_id, user_id, day, requests) VALUES (?, ?, ?, 1)
ON CONFLICT (org_id, user_id, day) DO UPDATE SET requests = requests + 1;

-- name: AddAISpending :exec
INSERT INTO ai_usage (org_id, user_id, day, usd) VALUES (?, ?, ?, ?)
ON CONFLICT (org_id, user_id, day) DO UPDATE SET usd = usd + excluded.usd;

-- name: GetAIMonth :one
SELECT CAST(COALESCE(SUM(usd), 0) AS REAL) AS usd, CAST(COALESCE(SUM(requests), 0) AS INTEGER) AS requests
FROM ai_usage WHERE org_id = ? AND day >= sqlc.arg(from_day);

-- name: GetAITopUser :one
SELECT COALESCE(u.name, '') AS name, CAST(SUM(a.requests) AS INTEGER) AS requests
FROM ai_usage AS a LEFT JOIN users AS u ON u.id = a.user_id
WHERE a.org_id = ? AND a.day >= sqlc.arg(from_day)
GROUP BY a.user_id ORDER BY requests DESC, a.user_id LIMIT 1;

-- name: GetAIDay :one
SELECT requests FROM ai_usage WHERE org_id = ? AND user_id = ? AND day = ?;
