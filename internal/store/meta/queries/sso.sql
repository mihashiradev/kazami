-- name: ListSSO :many
-- Organizations people may sign in to through an identity provider.
SELECT sqlc.embed(sso_settings), orgs.slug FROM sso_settings JOIN orgs ON orgs.id = sso_settings.org_id
WHERE sso_settings.enabled = 1 AND orgs.state = 'active'
ORDER BY orgs.created_at, orgs.id;

-- name: UpdateSSOSettings :execrows
UPDATE sso_settings
SET enabled = ?, protocol = ?, provider = ?, issuer = ?, client_id = ?, secret = ?, secret_last4 = ?, secret_set_at = ?,
    scopes = ?, claim_email = ?, claim_name = ?, claim_groups = ?, saml_metadata_url = ?, saml_fingerprint = ?,
    jit = ?, default_role = ?, enforce = ?, domains = ?, last_test = ?, updated_at = ?, version = version + 1
WHERE org_id = ? AND version = ?;

-- name: SetSSOTest :exec
-- Not a change of the settings, so the version stays.
UPDATE sso_settings SET last_test = ? WHERE org_id = ?;

-- name: ListGroupMappings :many
SELECT * FROM sso_group_mappings WHERE org_id = ? ORDER BY position;

-- name: AddGroupMapping :exec
INSERT INTO sso_group_mappings (org_id, group_name, role_id, position) VALUES (?, ?, ?, ?);

-- name: DeleteGroupMappings :exec
DELETE FROM sso_group_mappings WHERE org_id = ?;

-- name: GetIdentity :one
SELECT * FROM sso_identities WHERE org_id = ? AND protocol = ? AND issuer = ? AND subject = ?;

-- name: AddIdentity :exec
INSERT INTO sso_identities (org_id, protocol, issuer, subject, user_id, confirmed, created_at, last_used_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (org_id, protocol, issuer, subject) DO UPDATE
SET confirmed = max(confirmed, excluded.confirmed), last_used_at = excluded.last_used_at;

-- name: TouchIdentity :exec
UPDATE sso_identities SET last_used_at = ? WHERE org_id = ? AND protocol = ? AND issuer = ? AND subject = ?;

-- name: DeleteIdentities :exec
DELETE FROM sso_identities WHERE org_id = ? AND protocol = ?;

-- name: DeleteUserIdentities :exec
DELETE FROM sso_identities WHERE org_id = ? AND user_id = ?;

-- name: UnconfirmIdentities :exec
-- After a change of the password only its new owner can say which accounts are theirs.
UPDATE sso_identities SET confirmed = 0 WHERE user_id = ?;

-- name: UseOnce :execrows
INSERT INTO sso_used (id_hash, expires_at) VALUES (?, ?) ON CONFLICT (id_hash) DO NOTHING;

-- name: DeleteExpiredUsed :exec
DELETE FROM sso_used WHERE expires_at <= sqlc.arg(now);
