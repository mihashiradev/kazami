-- name: CreateProject :exec
INSERT INTO projects (org_id, id, store_id, name, letter, tint, description, retention_days, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListProjects :many
-- Someone without access to all projects sees only those where they have a role.
SELECT * FROM projects
WHERE projects.org_id = sqlc.arg(org_id)
  AND (CAST(sqlc.arg(all_projects) AS INTEGER) = 1 OR projects.id IN (
      SELECT project_members.project_id FROM project_members
      WHERE project_members.org_id = sqlc.arg(org_id) AND project_members.user_id = sqlc.arg(user_id)))
ORDER BY projects.created_at, projects.id;

-- name: GetProject :one
SELECT * FROM projects WHERE org_id = ? AND id = ?;

-- name: UpdateProject :execrows
UPDATE projects
SET name = ?, letter = ?, tint = ?, description = ?, retention_days = ?, updated_at = ?, version = version + 1
WHERE org_id = ? AND id = ? AND version = ?;

-- name: DeleteProject :execrows
DELETE FROM projects WHERE org_id = ? AND id = ?;

-- name: ListProjectMembers :many
SELECT sqlc.embed(project_members), sqlc.embed(users) FROM project_members
JOIN users ON users.id = project_members.user_id
JOIN org_members ON org_members.org_id = project_members.org_id AND org_members.user_id = project_members.user_id
WHERE project_members.org_id = ? AND org_members.status = 'active'
ORDER BY project_members.created_at, users.id;

-- name: ListUserProjectRoles :many
SELECT org_id, project_id, role FROM project_members WHERE user_id = ?;

-- name: GetProjectMember :one
SELECT * FROM project_members WHERE org_id = ? AND project_id = ? AND user_id = ?;

-- name: SetProjectMember :exec
INSERT INTO project_members (org_id, project_id, user_id, role, created_at) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (org_id, project_id, user_id) DO UPDATE SET role = excluded.role;

-- name: DeleteProjectMember :execrows
DELETE FROM project_members WHERE org_id = ? AND project_id = ? AND user_id = ?;

-- name: CountProjectOwners :one
SELECT count(*) FROM project_members
JOIN org_members ON org_members.org_id = project_members.org_id AND org_members.user_id = project_members.user_id
WHERE project_members.org_id = ? AND project_members.project_id = ? AND project_members.role = 'owner' AND org_members.status = 'active';
