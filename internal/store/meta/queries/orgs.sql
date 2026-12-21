-- name: CreateOrg :exec
INSERT INTO orgs (id, slug, name, timezone, time_format, contact_email, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetOrg :one
SELECT * FROM orgs WHERE id = ?;

-- name: AddMember :exec
INSERT INTO org_members (org_id, user_id, role_id, invited_by, invited_at, joined_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: GetMember :one
SELECT * FROM org_members WHERE org_id = ? AND user_id = ?;

-- name: ListMemberships :many
SELECT sqlc.embed(orgs), org_members.role_id, sqlc.embed(security_settings)
FROM org_members
JOIN orgs ON orgs.id = org_members.org_id
JOIN security_settings ON security_settings.org_id = org_members.org_id
WHERE org_members.user_id = ? AND org_members.status = 'active' AND orgs.state = 'active'
ORDER BY org_members.joined_at, orgs.id;

-- name: ListRoleIDs :many
SELECT id FROM roles WHERE org_id IS NULL OR org_id = ?;

-- name: ListOwners :many
SELECT * FROM users
WHERE status = 'active' AND id IN (SELECT user_id FROM org_members WHERE role_id = 'owner' AND org_members.status = 'active')
ORDER BY created_at, id;

-- name: CreateInvite :exec
INSERT INTO invites (id, org_id, email, role_id, token_hash, expires_at, invited_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetInvite :one
SELECT * FROM invites WHERE org_id = ? AND id = ? AND accepted_at IS NULL;

-- name: GetInviteByHash :one
SELECT sqlc.embed(invites), sqlc.embed(orgs) FROM invites
JOIN orgs ON orgs.id = invites.org_id
-- The slice goes last: it grows into several placeholders and would shift the numbers of the next ones.
WHERE invites.accepted_at IS NULL AND invites.expires_at > sqlc.arg(now) AND invites.token_hash IN (sqlc.slice(hashes));

-- name: RenewInvite :exec
UPDATE invites SET token_hash = ?, expires_at = ?, updated_at = ? WHERE id = ?;

-- name: AcceptInvite :execrows
UPDATE invites SET accepted_at = ?, updated_at = ? WHERE id = ? AND accepted_at IS NULL;

-- name: DeleteInvite :execrows
DELETE FROM invites WHERE org_id = ? AND id = ? AND accepted_at IS NULL;

-- name: DeletePendingInvite :exec
DELETE FROM invites WHERE org_id = ? AND email = ? AND accepted_at IS NULL;

-- name: IsMember :one
SELECT count(*) FROM org_members JOIN users ON users.id = org_members.user_id
WHERE org_members.org_id = ? AND users.email = ?;
