-- name: ListRoles :many
-- System roles come first, from the widest to the narrowest.
SELECT * FROM roles WHERE org_id IS NULL OR org_id = ? ORDER BY org_id IS NOT NULL, instr('owner admin editor viewer', id), id;

-- name: GetRole :one
SELECT * FROM roles WHERE id = sqlc.arg(id) AND (org_id IS NULL OR org_id = sqlc.arg(org_id));

-- name: CreateRole :exec
INSERT INTO roles (id, org_id, name, description, perms, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: UpdateRole :execrows
UPDATE roles SET name = ?, description = ?, perms = ?, updated_at = ?, version = version + 1 WHERE id = ? AND version = ?;

-- name: DeleteRole :execrows
DELETE FROM roles WHERE org_id = ? AND id = ?;

-- name: ListRoleUse :many
SELECT role_id, count(*) AS users FROM org_members WHERE org_id = ? GROUP BY role_id;

-- name: ReplaceMemberRole :exec
UPDATE org_members SET role_id = sqlc.arg(new_role) WHERE org_id = sqlc.arg(org_id) AND role_id = sqlc.arg(old_role);

-- name: ReplaceInviteRole :exec
UPDATE invites SET role_id = sqlc.arg(new_role) WHERE org_id = sqlc.arg(org_id) AND role_id = sqlc.arg(old_role);

-- name: ReplaceMappingRole :exec
UPDATE sso_group_mappings SET role_id = sqlc.arg(new_role) WHERE org_id = sqlc.arg(org_id) AND role_id = sqlc.arg(old_role);

-- name: ReplaceDefaultRole :exec
UPDATE sso_settings SET default_role = sqlc.arg(new_role), version = version + 1
WHERE org_id = sqlc.arg(org_id) AND default_role = sqlc.arg(old_role);
