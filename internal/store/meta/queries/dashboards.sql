-- name: ListDashboards :many
SELECT * FROM dashboards WHERE org_id = ? ORDER BY updated_at DESC, id;

-- name: GetDashboard :one
SELECT * FROM dashboards WHERE org_id = ? AND id = ?;

-- name: CountDashboards :one
SELECT count(*) FROM dashboards WHERE org_id = ?;

-- name: CreateDashboard :exec
INSERT INTO dashboards (org_id, id, project_id, title, description, tags, icon, color, variables, widgets, created_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateDashboard :exec
UPDATE dashboards SET project_id = ?, title = ?, description = ?, tags = ?, icon = ?, color = ?, variables = ?, widgets = ?, updated_at = ?, version = version + 1
WHERE org_id = ? AND id = ?;

-- name: DeleteDashboard :exec
DELETE FROM dashboards WHERE org_id = ? AND id = ?;

-- name: ListFavoriteDashboards :many
SELECT dashboard_id FROM dashboard_favorites WHERE user_id = ? AND org_id = ?;

-- name: AddFavoriteDashboard :exec
INSERT INTO dashboard_favorites (user_id, org_id, dashboard_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteFavoriteDashboard :exec
DELETE FROM dashboard_favorites WHERE user_id = ? AND org_id = ? AND dashboard_id = ?;

-- name: ListOrgsWithoutDashboards :many
SELECT orgs.id, CAST(COALESCE((SELECT users.lang FROM org_members JOIN users ON users.id = org_members.user_id
    WHERE org_members.org_id = orgs.id AND org_members.role_id = 'owner' ORDER BY org_members.joined_at LIMIT 1), 'en') AS TEXT) AS lang
FROM orgs WHERE orgs.dashboards_ready = 0 AND orgs.state = 'active';

-- name: SetDashboardsReady :exec
UPDATE orgs SET dashboards_ready = 1 WHERE id = ?;
