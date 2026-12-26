-- name: ListJoinedServices :many
SELECT project_id, name FROM joined_services WHERE org_id = ?;

-- name: JoinServices :exec
INSERT INTO joined_services (org_id, project_id, name) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- name: SplitServices :exec
DELETE FROM joined_services WHERE org_id = ? AND project_id IS ? AND name = ?;

-- name: ListPrograms :many
-- Programs that send their data themselves.
SELECT * FROM sources WHERE org_id = ? AND kind = 'otlp' AND project_id IS NOT NULL AND rejected_at IS NULL ORDER BY created_at, id;

-- name: ListServiceTargets :many
-- Targets that agents read from containers.
SELECT sources.id, sources.name, sources.project_id, scrape_targets.host_id, scrape_targets.container FROM scrape_targets
JOIN sources ON sources.org_id = scrape_targets.org_id AND sources.id = scrape_targets.source_id
WHERE scrape_targets.org_id = ? AND scrape_targets.host_id IS NOT NULL AND scrape_targets.container <> '' ORDER BY sources.created_at, sources.id;

-- name: FindDockerContainer :one
-- A container by the beginning of its id, on the hosts of a project.
SELECT containers.host_id, containers.name, containers.compose_project, containers.compose_service FROM containers
JOIN hosts ON hosts.org_id = containers.org_id AND hosts.id = containers.host_id AND hosts.removed_at IS NULL
WHERE containers.org_id = sqlc.arg(org_id) AND containers.removed_at IS NULL AND hosts.project_id = sqlc.arg(project_id)
    AND substr(containers.docker_id, 1, 12) = CAST(sqlc.arg(short_id) AS TEXT)
LIMIT 1;

-- name: HasContainerGroup :one
SELECT EXISTS (
    SELECT 1 FROM containers JOIN hosts ON hosts.org_id = containers.org_id AND hosts.id = containers.host_id AND hosts.removed_at IS NULL
    WHERE containers.org_id = sqlc.arg(org_id) AND containers.host_id = sqlc.arg(host_id) AND containers.removed_at IS NULL
        AND CASE WHEN containers.compose_service = '' THEN containers.name ELSE containers.compose_project || '/' || containers.compose_service END = CAST(sqlc.arg(name) AS TEXT)
);

-- name: LinkSource :exec
-- The hub (linked = 0) never changes the choice of a person.
UPDATE sources SET host_id = sqlc.arg(host_id), container = sqlc.arg(container), linked = sqlc.arg(linked)
WHERE org_id = sqlc.arg(org_id) AND id = sqlc.arg(id) AND linked <= sqlc.arg(linked);
