-- name: ListChecks :many
SELECT sqlc.embed(checks), CAST(COALESCE(hosts.name, '') AS TEXT) AS host_name, CAST(COALESCE(hosts.checks, '') AS TEXT) AS host_checks,
    CAST(COALESCE(hosts.online AND hosts.removed_at IS NULL, 0) AS INTEGER) AS host_online
FROM checks LEFT JOIN hosts ON hosts.org_id = checks.org_id AND hosts.id = checks.host_id
WHERE checks.org_id = ? ORDER BY checks.name;

-- name: GetCheck :one
SELECT sqlc.embed(checks), CAST(COALESCE(hosts.name, '') AS TEXT) AS host_name, CAST(COALESCE(hosts.checks, '') AS TEXT) AS host_checks,
    CAST(COALESCE(hosts.online AND hosts.removed_at IS NULL, 0) AS INTEGER) AS host_online
FROM checks LEFT JOIN hosts ON hosts.org_id = checks.org_id AND hosts.id = checks.host_id
WHERE checks.org_id = ? AND checks.id = ?;

-- name: FindCheckByName :one
SELECT * FROM checks WHERE org_id = ? AND name = ?;

-- name: CountChecks :one
SELECT count(*) FROM checks WHERE org_id = ?;

-- name: CreateCheck :exec
INSERT INTO checks (org_id, id, project_id, name, kind, target, options, interval_s, host_id, created_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateCheck :exec
UPDATE checks SET project_id = ?, name = ?, kind = ?, target = ?, options = ?, interval_s = ?, host_id = ?, paused_at = ?,
    state = ?, since = ?, last_at = ?, code = ?, detail = ?, cert_from = ?, cert_to = ?, updated_at = ?, version_n = version_n + 1
WHERE org_id = ? AND id = ?;

-- name: SetCheckResult :exec
UPDATE checks SET state = ?, since = ?, last_at = ?, took_us = ?, code = ?, detail = ?, status = ?, cert_from = ?, cert_to = ? WHERE org_id = ? AND id = ?;

-- name: DeleteCheck :exec
DELETE FROM checks WHERE org_id = ? AND id = ?;

-- name: UnbindChecks :exec
UPDATE checks SET project_id = NULL, version_n = version_n + 1 WHERE org_id = ? AND project_id = ?;

-- name: ListAllChecks :many
SELECT org_id, id, project_id, name, target FROM checks;

-- name: ForgetCheckResults :exec
-- When checks are turned off. Results that are on their way do not fit the new version.
UPDATE checks SET state = '', since = NULL, last_at = NULL, code = '', detail = '', cert_from = NULL, cert_to = NULL, version_n = version_n + 1
WHERE paused_at IS NULL;

-- name: EndAllIncidents :exec
UPDATE check_incidents SET ended_at = ? WHERE ended_at IS NULL;

-- name: CountWorkingChecks :one
SELECT count(*) FROM checks JOIN orgs ON orgs.id = checks.org_id AND orgs.state = 'active' WHERE checks.paused_at IS NULL;

-- name: CountOpenStatusPages :one
SELECT count(*) FROM status_pages JOIN orgs ON orgs.id = status_pages.org_id AND orgs.state = 'active' WHERE status_pages.enabled = 1;

-- name: ListHubChecks :many
-- What the hub itself has to ask.
SELECT checks.* FROM checks JOIN orgs ON orgs.id = checks.org_id AND orgs.state = 'active'
WHERE checks.host_id IS NULL AND checks.paused_at IS NULL;

-- name: ListHostChecks :many
SELECT * FROM checks WHERE org_id = ? AND host_id = ? AND paused_at IS NULL ORDER BY created_at, id;

-- name: GetWorkingCheck :one
SELECT sqlc.embed(checks), projects.store_id, orgs.timezone, CAST(COALESCE(hosts.name, '') AS TEXT) AS host_name FROM checks
JOIN orgs ON orgs.id = checks.org_id
LEFT JOIN projects ON projects.org_id = checks.org_id AND projects.id = checks.project_id
LEFT JOIN hosts ON hosts.org_id = checks.org_id AND hosts.id = checks.host_id
WHERE checks.org_id = ? AND checks.id = ?;

-- name: AddCheckDay :exec
INSERT INTO check_days (org_id, check_id, day, good, total, took_us) VALUES (?, ?, ?, ?, 1, ?)
ON CONFLICT (org_id, check_id, day) DO UPDATE SET good = good + excluded.good, total = total + 1, took_us = took_us + excluded.took_us;

-- name: ListCheckDays :many
SELECT * FROM check_days WHERE org_id = ? AND day >= ? ORDER BY check_id, day;

-- name: ListDaysOfCheck :many
SELECT * FROM check_days WHERE org_id = ? AND check_id = ? AND day >= ? ORDER BY day;

-- name: StartIncident :exec
INSERT INTO check_incidents (org_id, check_id, started_at, code, detail) VALUES (?, ?, ?, ?, ?);

-- name: EndIncidents :exec
UPDATE check_incidents SET ended_at = ? WHERE org_id = ? AND check_id = ? AND ended_at IS NULL;

-- name: ListIncidents :many
SELECT * FROM check_incidents WHERE org_id = ? AND check_id = ? ORDER BY started_at DESC, id DESC LIMIT ?;

-- name: DeleteOldCheckDays :exec
DELETE FROM check_days WHERE day < ?;

-- name: DeleteOldIncidents :exec
DELETE FROM check_incidents WHERE ended_at < ?;

-- name: ListStatusPages :many
SELECT * FROM status_pages WHERE org_id = ? ORDER BY title, id;

-- name: GetStatusPage :one
SELECT * FROM status_pages WHERE org_id = ? AND id = ?;

-- name: FindStatusPage :one
SELECT status_pages.* FROM status_pages JOIN orgs ON orgs.id = status_pages.org_id AND orgs.state = 'active'
WHERE status_pages.slug = ? AND status_pages.enabled = 1;

-- name: StatusSlugTaken :one
SELECT count(*) FROM status_pages WHERE slug = ? AND id <> ?;

-- name: CountStatusPages :one
SELECT count(*) FROM status_pages WHERE org_id = ?;

-- name: CreateStatusPage :exec
INSERT INTO status_pages (org_id, id, slug, title, text, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateStatusPage :exec
UPDATE status_pages SET slug = ?, title = ?, text = ?, enabled = ?, updated_at = ?, version_n = version_n + 1 WHERE org_id = ? AND id = ?;

-- name: DeleteStatusPage :exec
DELETE FROM status_pages WHERE org_id = ? AND id = ?;

-- name: ListPageChecks :many
SELECT * FROM status_page_checks WHERE org_id = ? ORDER BY page_id, position;

-- name: ListShownChecks :many
SELECT sqlc.embed(checks), status_page_checks.name AS public_name FROM status_page_checks
JOIN checks ON checks.org_id = status_page_checks.org_id AND checks.id = status_page_checks.check_id
WHERE status_page_checks.org_id = ? AND status_page_checks.page_id = ? ORDER BY status_page_checks.position;

-- name: AddPageCheck :exec
INSERT INTO status_page_checks (org_id, page_id, check_id, position, name) VALUES (?, ?, ?, ?, ?);

-- name: DeletePageChecks :exec
DELETE FROM status_page_checks WHERE org_id = ? AND page_id = ?;
