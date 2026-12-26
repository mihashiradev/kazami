-- name: ListAlertRules :many
SELECT * FROM alert_rules WHERE org_id = ? ORDER BY created_at DESC, id DESC;

-- name: GetAlertRule :one
SELECT * FROM alert_rules WHERE org_id = ? AND id = ?;

-- name: CountAlertRules :one
SELECT count(*) FROM alert_rules WHERE org_id = ?;

-- name: ListWorkingRules :many
SELECT alert_rules.* FROM alert_rules JOIN orgs ON orgs.id = alert_rules.org_id
WHERE alert_rules.enabled = 1 AND orgs.state = 'active' ORDER BY alert_rules.org_id, alert_rules.id;

-- name: CreateAlertRule :exec
INSERT INTO alert_rules (org_id, id, project_id, name, query, op, threshold, for_ms, severity, summary, labels, enabled, created_by, created_at, updated_at, kind, log, template)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: FindTemplateRule :one
SELECT * FROM alert_rules WHERE org_id = ? AND project_id IS ? AND template = ?;

-- name: SetAlertRuleEnabled :exec
UPDATE alert_rules SET enabled = ?, updated_at = ?, version = version + 1 WHERE org_id = ? AND id = ?;

-- name: UpdateAlertRule :exec
UPDATE alert_rules SET project_id = ?, name = ?, query = ?, op = ?, threshold = ?, for_ms = ?, severity = ?, summary = ?, labels = ?, enabled = ?,
    kind = ?, log = ?, updated_at = ?, last_error = '', version = version + 1 WHERE org_id = ? AND id = ?;

-- name: DeleteAlertRule :exec
DELETE FROM alert_rules WHERE org_id = ? AND id = ?;

-- name: SetRuleEvaluated :exec
UPDATE alert_rules SET last_eval_at = ?, last_error = ? WHERE org_id = ? AND id = ?;

-- name: ListAlerts :many
SELECT * FROM alerts;

-- name: PutAlert :exec
INSERT INTO alerts (org_id, id, rule_id, series, state, since, fired_at, value, line, cause) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, id) DO UPDATE SET state = excluded.state, since = excluded.since, fired_at = excluded.fired_at, value = excluded.value, cause = excluded.cause;

-- name: AckAlert :exec
UPDATE alerts SET acked_by = ?, acked_at = ?, ack_note = ? WHERE org_id = ? AND id = ?;

-- name: DeleteAlert :exec
DELETE FROM alerts WHERE org_id = ? AND id = ?;

-- name: DeleteRuleAlerts :exec
DELETE FROM alerts WHERE org_id = ? AND rule_id = ?;

-- name: AddAlertEvent :exec
INSERT INTO alert_events (id, org_id, at, kind, alert_id, rule_id, project_id, labels, value, unit, by_name, note) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListAlertEvents :many
SELECT * FROM alert_events WHERE org_id = sqlc.arg(org_id) AND id < sqlc.arg(before) AND (sqlc.arg(project) = '' OR project_id = sqlc.arg(project))
    AND (sqlc.arg(who) = '' OR (sqlc.arg(who) = 'people') = (kind NOT IN ('fired', 'resolved')))
ORDER BY id DESC LIMIT sqlc.arg(limit);

-- name: ListEventsOfAlert :many
SELECT * FROM alert_events WHERE org_id = ? AND alert_id = ? ORDER BY id DESC LIMIT ?;

-- name: DeleteOldAlertEvents :exec
DELETE FROM alert_events WHERE at < ?;

-- name: ListSilences :many
SELECT * FROM silences WHERE org_id = ? ORDER BY starts_at DESC, id DESC;

-- name: GetSilence :one
SELECT * FROM silences WHERE org_id = ? AND id = ?;

-- name: ListActiveSilences :many
SELECT * FROM silences WHERE org_id = sqlc.arg(org_id) AND ends_at > sqlc.arg(now) AND starts_at <= sqlc.arg(now);

-- name: CreateSilence :exec
INSERT INTO silences (org_id, id, matchers, starts_at, ends_at, comment, author, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateSilence :exec
UPDATE silences SET matchers = ?, starts_at = ?, ends_at = ?, comment = ? WHERE org_id = ? AND id = ?;

-- name: DeleteSilence :exec
DELETE FROM silences WHERE org_id = ? AND id = ?;

-- name: DeleteOldSilences :exec
DELETE FROM silences WHERE ends_at < ?;

-- name: ListOrgsWithoutRules :many
SELECT orgs.id, CAST(COALESCE((SELECT users.lang FROM org_members JOIN users ON users.id = org_members.user_id
    WHERE org_members.org_id = orgs.id AND org_members.role_id = 'owner' ORDER BY org_members.joined_at LIMIT 1), 'en') AS TEXT) AS lang
FROM orgs WHERE orgs.alerts_ready = 0 AND orgs.state = 'active';

-- name: SetAlertsReady :exec
UPDATE orgs SET alerts_ready = 1, checks_ready = 1, clusters_ready = 1, kubernetes_ready = 1 WHERE id = ?;

-- name: ListOrgsWithoutCheckRules :many
-- They are older than checks.
SELECT orgs.id, CAST(COALESCE((SELECT users.lang FROM org_members JOIN users ON users.id = org_members.user_id
    WHERE org_members.org_id = orgs.id AND org_members.role_id = 'owner' ORDER BY org_members.joined_at LIMIT 1), 'en') AS TEXT) AS lang
FROM orgs WHERE orgs.checks_ready = 0 AND orgs.state = 'active';

-- name: ListOrgsWithoutClusterRules :many
-- They are older than clusters.
SELECT orgs.id, CAST(COALESCE((SELECT users.lang FROM org_members JOIN users ON users.id = org_members.user_id
    WHERE org_members.org_id = orgs.id AND org_members.role_id = 'owner' ORDER BY org_members.joined_at LIMIT 1), 'en') AS TEXT) AS lang
FROM orgs WHERE orgs.clusters_ready = 0 AND orgs.state = 'active';

-- name: ListOrgsWithoutKubernetesRules :many
-- They are older than Kubernetes.
SELECT orgs.id, CAST(COALESCE((SELECT users.lang FROM org_members JOIN users ON users.id = org_members.user_id
    WHERE org_members.org_id = orgs.id AND org_members.role_id = 'owner' ORDER BY org_members.joined_at LIMIT 1), 'en') AS TEXT) AS lang
FROM orgs WHERE orgs.kubernetes_ready = 0 AND orgs.state = 'active';
