-- name: GetHost :one
SELECT sqlc.embed(hosts), projects.store_id FROM hosts
LEFT JOIN projects ON projects.org_id = hosts.org_id AND projects.id = hosts.project_id
WHERE hosts.org_id = ? AND hosts.id = ?;

-- name: GetHostByName :one
SELECT * FROM hosts WHERE org_id = ? AND name = ? AND removed_at IS NULL;

-- name: ListHosts :many
SELECT * FROM hosts WHERE org_id = ? AND removed_at IS NULL ORDER BY name;

-- name: ListAllHosts :many
SELECT sqlc.embed(hosts), projects.store_id FROM hosts
JOIN orgs ON orgs.id = hosts.org_id AND orgs.state = 'active'
LEFT JOIN projects ON projects.org_id = hosts.org_id AND projects.id = hosts.project_id
WHERE hosts.removed_at IS NULL;

-- name: SetHostOnline :exec
UPDATE hosts SET online = ?, status_since = ? WHERE org_id = ? AND id = ?;

-- name: MoveHost :exec
UPDATE hosts SET project_id = ?, project_chosen = 1 WHERE org_id = ? AND id = ?;

-- name: FindHostAlias :one
SELECT hosts.* FROM host_aliases
JOIN hosts ON hosts.org_id = host_aliases.org_id AND hosts.id = host_aliases.host_id
WHERE host_aliases.org_id = ? AND host_aliases.name = ? AND hosts.removed_at IS NULL;

-- name: SetHostAlias :exec
INSERT INTO host_aliases (org_id, name, host_id, created_at) VALUES (?, ?, ?, ?)
ON CONFLICT (org_id, name) DO UPDATE SET host_id = excluded.host_id, created_at = excluded.created_at;

-- name: FirstHostOfKey :one
SELECT * FROM hosts WHERE org_id = ? AND ingest_key_id = ? AND removed_at IS NULL ORDER BY first_seen_at LIMIT 1;

-- name: CountHosts :one
SELECT count(*) FROM hosts WHERE org_id = ? AND removed_at IS NULL;

-- name: CountProjectHosts :one
SELECT count(*) FROM hosts WHERE org_id = ? AND project_id = ?;

-- name: PutHost :exec
INSERT INTO hosts (
    org_id, id, name, hostname, project_id, project_hint, ingest_key_id, os, kernel, arch, cpu_model, cpu_cores, memory_bytes,
    ips, tags, agent_version, docker_version, insecure_tls, problems, containers_running, containers_total, boot_at,
    first_seen_at, last_report_at, online, status_since, project_chosen, actions, scrape, programs, log_access, checks, processes, node_id, node_cluster,
    cluster_id, left_cluster_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, id) DO UPDATE SET
    name = excluded.name, hostname = excluded.hostname, project_id = excluded.project_id, project_hint = excluded.project_hint,
    ingest_key_id = excluded.ingest_key_id, os = excluded.os, kernel = excluded.kernel, arch = excluded.arch,
    cpu_model = excluded.cpu_model, cpu_cores = excluded.cpu_cores, memory_bytes = excluded.memory_bytes, ips = excluded.ips,
    tags = excluded.tags, agent_version = excluded.agent_version, docker_version = excluded.docker_version,
    insecure_tls = excluded.insecure_tls, problems = excluded.problems, containers_running = excluded.containers_running,
    containers_total = excluded.containers_total, boot_at = excluded.boot_at, last_report_at = excluded.last_report_at, online = 1, status_since = excluded.status_since,
    project_chosen = excluded.project_chosen, actions = excluded.actions, scrape = excluded.scrape, programs = excluded.programs, log_access = excluded.log_access, checks = excluded.checks, processes = excluded.processes,
    node_id = excluded.node_id, node_cluster = excluded.node_cluster, cluster_id = excluded.cluster_id, left_cluster_at = excluded.left_cluster_at, removed_at = NULL, archived = 0;

-- name: TouchHostSample :exec
UPDATE hosts SET last_sample_at = ? WHERE org_id = ? AND id = ?;

-- name: RemoveHost :exec
UPDATE hosts SET removed_at = ?, project_id = NULL, project_chosen = 0 WHERE org_id = ? AND id = ?;

-- name: SetHostLogs :exec
UPDATE hosts SET logs_containers = ?, logs_system = ?, log_files = ? WHERE org_id = ? AND id = ?;
