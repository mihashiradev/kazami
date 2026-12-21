-- name: ListChannels :many
SELECT * FROM channels WHERE org_id = ? ORDER BY created_at, id;

-- name: GetChannel :one
SELECT * FROM channels WHERE org_id = ? AND id = ?;

-- name: CreateChannel :exec
INSERT INTO channels (org_id, id, type, name, config, secret, secret_last4, enabled, send_resolved, lang, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateChannel :exec
UPDATE channels SET name = ?, config = ?, secret = ?, secret_last4 = ?, enabled = ?, send_resolved = ?, lang = ?, updated_at = ?, version = version + 1
WHERE org_id = ? AND id = ?;

-- name: SetChannelResult :exec
UPDATE channels SET last_at = ?, last_error = ? WHERE org_id = ? AND id = ?;

-- name: DeleteChannel :exec
DELETE FROM channels WHERE org_id = ? AND id = ?;

-- name: ListRoutes :many
SELECT * FROM routes WHERE org_id = ? ORDER BY is_default, position, id;

-- name: GetRoute :one
SELECT * FROM routes WHERE org_id = ? AND id = ?;

-- name: PutRoute :exec
INSERT INTO routes (org_id, id, is_default, position, name, matchers, channels, continues, group_by, wait_ms, repeat_ms, enabled, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, id) DO UPDATE SET name = excluded.name, matchers = excluded.matchers, channels = excluded.channels, continues = excluded.continues,
    group_by = excluded.group_by, wait_ms = excluded.wait_ms, repeat_ms = excluded.repeat_ms, enabled = excluded.enabled, updated_at = excluded.updated_at, version = version + 1;

-- name: MoveRoute :exec
UPDATE routes SET position = ? WHERE org_id = ? AND id = ?;

-- name: SetRouteChannels :exec
UPDATE routes SET channels = ?, updated_at = ?, version = version + 1 WHERE org_id = ? AND id = ?;

-- name: DeleteRoute :exec
DELETE FROM routes WHERE org_id = ? AND id = ?;

-- name: GetNotifyState :one
SELECT state FROM notify_state WHERE org_id = ?;

-- name: SetNotifyState :exec
INSERT INTO notify_state (org_id, state) VALUES (?, ?) ON CONFLICT (org_id) DO UPDATE SET state = excluded.state;

-- name: AddDelivery :exec
INSERT INTO deliveries (id, org_id, at, kind, target, route_id, alerts, status, error, latency_ms, attempts, next_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListQueue :many
SELECT * FROM deliveries WHERE status = 'queued' ORDER BY id;

-- name: SetDeliveryResult :exec
UPDATE deliveries SET status = ?, error = ?, latency_ms = ?, attempts = ?, next_at = ? WHERE id = ?;

-- name: DropQueued :exec
UPDATE deliveries SET status = 'skipped' WHERE org_id = ? AND target = ? AND status = 'queued';

-- name: ListDeliveries :many
SELECT * FROM deliveries WHERE org_id = sqlc.arg(org_id) AND target NOT LIKE 'user:%' AND id < sqlc.arg(before)
    AND (sqlc.arg(target) = '' OR target = sqlc.arg(target)) AND (sqlc.arg(status) = '' OR status = sqlc.arg(status))
    AND (sqlc.arg(alert) = '' OR EXISTS (SELECT 1 FROM json_each(deliveries.alerts) WHERE json_each.value ->> 'id' = sqlc.arg(alert)))
ORDER BY id DESC LIMIT sqlc.arg(limit);

-- name: CountDeliveries :many
SELECT target, status, count(*) AS n FROM deliveries WHERE org_id = ? AND target NOT LIKE 'user:%' GROUP BY target, status;

-- name: DeleteOldDeliveries :exec
DELETE FROM deliveries WHERE at < ? AND status <> 'queued';

-- name: ListPeopleToNotify :many
SELECT sqlc.embed(users), sqlc.embed(roles), user_prefs.value AS notify, user_telegram.chat_id, user_telegram.channel_id
FROM org_members JOIN users ON users.id = org_members.user_id JOIN roles ON roles.id = org_members.role_id
JOIN user_prefs ON user_prefs.user_id = users.id AND user_prefs.key = 'notify'
LEFT JOIN user_telegram ON user_telegram.org_id = org_members.org_id AND user_telegram.user_id = users.id
WHERE org_members.org_id = ? AND org_members.status = 'active' AND users.status = 'active';

-- name: ListTelegramLinks :many
SELECT sqlc.embed(user_telegram) FROM user_telegram WHERE user_telegram.user_id = ?;

-- name: PutTelegramLink :exec
INSERT INTO user_telegram (org_id, user_id, channel_id, chat_id, username, linked_at) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, user_id) DO UPDATE SET channel_id = excluded.channel_id, chat_id = excluded.chat_id, username = excluded.username, linked_at = excluded.linked_at;

-- name: DeleteTelegramLink :exec
DELETE FROM user_telegram WHERE org_id = ? AND user_id = ?;
