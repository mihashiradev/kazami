-- name: ListSources :many
SELECT sqlc.embed(sources), CAST(COALESCE(ingest_keys.name, '') AS TEXT) AS key_name, CAST(COALESCE(ingest_keys.prefix, '') AS TEXT) AS key_prefix,
    ingest_keys.revoked_at AS key_revoked_at
FROM sources LEFT JOIN ingest_keys ON ingest_keys.id = sources.ingest_key
WHERE sources.org_id = ? ORDER BY sources.created_at, sources.id;

-- name: GetSource :one
SELECT * FROM sources WHERE org_id = ? AND id = ?;

-- name: FindSource :one
SELECT sqlc.embed(sources), projects.store_id FROM sources
LEFT JOIN projects ON projects.org_id = sources.org_id AND projects.id = sources.project_id
WHERE sources.org_id = ? AND sources.kind = ? AND sources.identity = ?;

-- name: FindSourceByID :one
SELECT sqlc.embed(sources), projects.store_id FROM sources
LEFT JOIN projects ON projects.org_id = sources.org_id AND projects.id = sources.project_id
WHERE sources.org_id = ? AND sources.id = ?;

-- name: CountSources :one
SELECT count(*) FROM sources WHERE org_id = ?;

-- name: CountManualSources :one
-- Sources that people have added, not those that have appeared by themselves.
SELECT count(*) FROM sources WHERE org_id = ? AND substr(identity, 1, 3) = 'id:';

-- name: CountUnknownSyslog :one
SELECT count(*) FROM sources WHERE org_id = ? AND kind = 'syslog' AND project_id IS NULL;

-- name: CreateSource :exec
INSERT INTO sources (org_id, id, project_id, kind, identity, name, tags, ingest_key, transport, addr, version, resource, senders, first_seen, last_seen, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, kind, identity) DO NOTHING;

-- name: UpdateSource :exec
UPDATE sources SET project_id = ?, name = ?, tags = ?, rules = ?, senders = ?, paused_at = ?, updated_at = ?, version_n = version_n + 1
WHERE org_id = ? AND id = ?;

-- name: SetSourceRejected :exec
UPDATE sources SET rejected_at = ?, updated_at = ?, version_n = version_n + 1 WHERE org_id = ? AND id = ?;

-- name: RestoreRejectedSources :execrows
UPDATE sources SET rejected_at = NULL, updated_at = ?, version_n = version_n + 1 WHERE org_id = ? AND rejected_at IS NOT NULL;

-- name: SeeSource :exec
UPDATE sources SET last_seen = max(COALESCE(last_seen, 0), sqlc.arg(at)), first_seen = COALESCE(first_seen, sqlc.arg(at)), signals = signals | sqlc.arg(signals),
    addr = CASE WHEN sqlc.arg(addr) = '' THEN addr ELSE sqlc.arg(addr) END, version = CASE WHEN sqlc.arg(version) = '' THEN version ELSE sqlc.arg(version) END
WHERE org_id = sqlc.arg(org_id) AND id = sqlc.arg(id);

-- name: DeleteSource :exec
DELETE FROM sources WHERE org_id = ? AND id = ?;

-- name: UnbindSources :exec
UPDATE sources SET project_id = NULL, version_n = version_n + 1 WHERE org_id = ? AND project_id = ?;

-- name: ListSyslogSources :many
SELECT sources.org_id, sources.id, sources.senders FROM sources JOIN orgs ON orgs.id = sources.org_id AND orgs.state = 'active'
WHERE sources.kind = 'syslog' AND sources.senders <> '[]';

-- name: ListSyslogSenders :many
SELECT sources.org_id, sources.id, sources.project_id, sources.identity, sources.senders FROM sources JOIN orgs ON orgs.id = sources.org_id AND orgs.state = 'active'
WHERE sources.kind = 'syslog';

-- name: SyslogOrg :one
SELECT id, syslog_unknown FROM orgs WHERE state = 'active' ORDER BY created_at, id LIMIT 1;

-- name: SetSyslogUnknown :exec
UPDATE orgs SET syslog_unknown = ? WHERE id = ?;

-- name: GetScrapeTarget :one
SELECT * FROM scrape_targets WHERE org_id = ? AND source_id = ?;

-- name: ListScrapeTargets :many
SELECT sqlc.embed(scrape_targets), sources.project_id, sources.paused_at, sources.rejected_at, sources.rules, sources.name, projects.store_id FROM scrape_targets
JOIN sources ON sources.org_id = scrape_targets.org_id AND sources.id = scrape_targets.source_id
JOIN orgs ON orgs.id = sources.org_id AND orgs.state = 'active'
LEFT JOIN projects ON projects.org_id = sources.org_id AND projects.id = sources.project_id
WHERE scrape_targets.host_id IS NULL;

-- name: ListHostTargets :many
-- Targets that the agent of a host reads.
SELECT sqlc.embed(scrape_targets), sources.identity, sources.name, sources.paused_at, sources.rejected_at, sources.updated_at FROM scrape_targets
JOIN sources ON sources.org_id = scrape_targets.org_id AND sources.id = scrape_targets.source_id
WHERE scrape_targets.org_id = ? AND scrape_targets.host_id = ? ORDER BY scrape_targets.source_id;

-- name: FindHostTarget :one
SELECT sqlc.embed(sources), projects.store_id FROM scrape_targets
JOIN sources ON sources.org_id = scrape_targets.org_id AND sources.id = scrape_targets.source_id
LEFT JOIN projects ON projects.org_id = sources.org_id AND projects.id = sources.project_id
WHERE scrape_targets.org_id = ? AND scrape_targets.source_id = ? AND scrape_targets.host_id = ?;

-- name: SetTargetURL :exec
UPDATE scrape_targets SET url = ? WHERE org_id = ? AND source_id = ?;

-- name: PutScrapeTarget :exec
INSERT INTO scrape_targets (org_id, source_id, url, interval_s, timeout_s, auth, username, secret, secret_last4, host_id, container, labeled, type, tls, secret_file)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, source_id) DO UPDATE SET url = excluded.url, interval_s = excluded.interval_s, timeout_s = excluded.timeout_s, auth = excluded.auth,
    username = excluded.username, secret = excluded.secret, secret_last4 = excluded.secret_last4,
    host_id = excluded.host_id, container = excluded.container, labeled = excluded.labeled,
    type = excluded.type, tls = excluded.tls, secret_file = excluded.secret_file;

-- name: SetScrapeResult :exec
UPDATE scrape_targets SET last_at = ?, last_ms = ?, last_samples = ?, last_error = ?, last_code = ? WHERE org_id = ? AND source_id = ?;
