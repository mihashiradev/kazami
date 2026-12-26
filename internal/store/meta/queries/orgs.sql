-- name: CreateOrg :exec
INSERT INTO orgs (id, slug, name, tint, timezone, week_start, time_format, contact_email, copied_from, workloads, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: SlugExists :one
SELECT count(*) FROM orgs WHERE slug = ?;

-- name: UpdateOrg :execrows
UPDATE orgs
SET name = ?, tint = ?, timezone = ?, week_start = ?, time_format = ?, contact_email = ?, workloads = ?, updated_at = ?, version = version + 1
WHERE id = ? AND version = ?;

-- name: MarkOrgDeleting :execrows
UPDATE orgs SET state = 'deleting', updated_at = ?, version = version + 1 WHERE id = ? AND state = 'active';

-- name: ListActiveOrgs :many
SELECT id FROM orgs WHERE state = 'active' ORDER BY id;

-- name: ListDeletingOrgs :many
SELECT id FROM orgs WHERE state = 'deleting' ORDER BY id;

-- name: DeleteOrg :exec
DELETE FROM orgs WHERE id = ? AND state = 'deleting';

-- name: ListOrgSizes :many
SELECT org_id, count(*) AS members FROM org_members
WHERE status = 'active' AND org_id IN (SELECT mine.org_id FROM org_members AS mine WHERE mine.user_id = sqlc.arg(user_id))
GROUP BY org_id;

-- name: GetOrg :one
SELECT * FROM orgs WHERE id = ?;

-- name: AddMember :exec
INSERT INTO org_members (org_id, user_id, role_id, invited_by, invited_at, joined_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: UpdateMemberRole :exec
UPDATE org_members SET role_id = ? WHERE org_id = ? AND user_id = ?;

-- name: UpdateMemberStatus :exec
UPDATE org_members SET status = ?, disabled_at = ? WHERE org_id = ? AND user_id = ?;

-- name: DeleteMember :execrows
DELETE FROM org_members WHERE org_id = ? AND user_id = ?;

-- name: CountOwners :one
SELECT count(*) FROM org_members JOIN users ON users.id = org_members.user_id
WHERE org_members.org_id = ? AND org_members.role_id = 'owner' AND org_members.status = 'active' AND users.status = 'active';

-- name: ListMembers :many
SELECT sqlc.embed(users), sqlc.embed(org_members), coalesce(inviter.name, '') AS inviter_name,
       EXISTS (SELECT 1 FROM sso_identities WHERE sso_identities.org_id = org_members.org_id AND sso_identities.user_id = users.id) AS linked
FROM org_members
JOIN users ON users.id = org_members.user_id
LEFT JOIN users AS inviter ON inviter.id = org_members.invited_by
WHERE org_members.org_id = ?
ORDER BY org_members.joined_at, users.id;

-- name: GetMember :one
SELECT sqlc.embed(users), sqlc.embed(org_members), sqlc.embed(roles),
       EXISTS (SELECT 1 FROM sso_identities WHERE sso_identities.org_id = org_members.org_id AND sso_identities.user_id = users.id) AS linked
FROM org_members
JOIN users ON users.id = org_members.user_id
JOIN roles ON roles.id = org_members.role_id
WHERE org_members.org_id = ? AND org_members.user_id = ?;

-- name: ListMemberOrgIDs :many
-- Organizations where a person has access at the moment.
SELECT org_members.org_id FROM org_members JOIN orgs ON orgs.id = org_members.org_id
WHERE org_members.user_id = ? AND org_members.status = 'active' AND orgs.state = 'active';

-- name: ListEveryMemberOrgIDs :many
-- Also those that have disabled the person: they may let them in again.
SELECT org_members.org_id FROM org_members JOIN orgs ON orgs.id = org_members.org_id
WHERE org_members.user_id = ? AND orgs.state = 'active';

-- name: IsShutOut :one
-- Every organization of the person has disabled them, and nobody invites them to a new one.
SELECT CAST(
    EXISTS (SELECT 1 FROM org_members WHERE org_members.user_id = sqlc.arg(user_id))
    AND NOT EXISTS (SELECT 1 FROM org_members WHERE org_members.user_id = sqlc.arg(user_id) AND org_members.status = 'active')
    AND NOT EXISTS (SELECT 1 FROM invites WHERE invites.email = sqlc.arg(email) AND invites.accepted_at IS NULL AND invites.expires_at > sqlc.arg(now))
AS INTEGER) AS shut_out;

-- name: ListMemberships :many
SELECT sqlc.embed(orgs), sqlc.embed(roles), sqlc.embed(security_settings),
       sso_settings.enabled AS sso_enabled, sso_settings.enforce AS sso_enforce, sso_settings.domains AS sso_domains,
       EXISTS (SELECT 1 FROM sso_identities WHERE sso_identities.org_id = orgs.id AND sso_identities.user_id = org_members.user_id) AS sso_linked,
       EXISTS (SELECT 1 FROM ai_settings WHERE ai_settings.org_id = orgs.id AND ai_settings.enabled = 1) AS ai_enabled
FROM org_members
JOIN orgs ON orgs.id = org_members.org_id
JOIN roles ON roles.id = org_members.role_id
JOIN security_settings ON security_settings.org_id = org_members.org_id
JOIN sso_settings ON sso_settings.org_id = org_members.org_id
WHERE org_members.user_id = ? AND org_members.status = 'active' AND orgs.state = 'active'
ORDER BY org_members.joined_at, orgs.id;

-- name: GetOrgBySlug :one
SELECT * FROM orgs WHERE slug = ? AND state = 'active';

-- name: ListOwners :many
SELECT * FROM users
WHERE status = 'active' AND id IN (SELECT user_id FROM org_members WHERE role_id = 'owner' AND org_members.status = 'active')
ORDER BY created_at, id;

-- name: CreateInvite :exec
INSERT INTO invites (id, org_id, email, role_id, projects, token_hash, expires_at, invited_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListInvites :many
SELECT sqlc.embed(invites), coalesce(users.name, '') AS inviter_name FROM invites
LEFT JOIN users ON users.id = invites.invited_by
WHERE invites.org_id = ? AND invites.accepted_at IS NULL
ORDER BY invites.created_at, invites.id;

-- name: GetPendingInvite :one
SELECT * FROM invites WHERE org_id = ? AND email = ? AND accepted_at IS NULL;

-- name: SetInviteProjects :exec
UPDATE invites SET projects = ? WHERE id = ?;

-- name: GetInvite :one
SELECT * FROM invites WHERE org_id = ? AND id = ? AND accepted_at IS NULL;

-- name: GetInviteByHash :one
SELECT sqlc.embed(invites), sqlc.embed(orgs) FROM invites
JOIN orgs ON orgs.id = invites.org_id AND orgs.state = 'active'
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
