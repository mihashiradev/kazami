-- name: CreateSecuritySettings :exec
INSERT INTO security_settings (org_id, updated_at) VALUES (?, ?);

-- name: GetSecuritySettings :one
SELECT * FROM security_settings WHERE org_id = ?;

-- name: UpdateSecuritySettings :execrows
UPDATE security_settings
SET password_login = ?, password_min = ?, mfa = ?, session_hours = ?, idle_minutes = ?, ip_allowlist = ?, audit_days = ?,
    updated_at = ?, version = version + 1
WHERE org_id = ? AND version = ?;

-- name: CreateSSOSettings :exec
INSERT INTO sso_settings (org_id, enabled, provider, issuer, client_id, secret, secret_last4, secret_set_at, jit, default_role, domains, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: CopySSOSettings :exec
-- Everything but the secret; it stays off until the secret is entered and checked.
INSERT INTO sso_settings (org_id, enabled, protocol, provider, issuer, client_id, scopes, claim_email, claim_name, claim_groups,
                          saml_metadata_url, saml_fingerprint, jit, default_role, enforce, domains, updated_at)
SELECT sqlc.arg(new_org), 0, src.protocol, src.provider, src.issuer, src.client_id, src.scopes, src.claim_email, src.claim_name,
       src.claim_groups, src.saml_metadata_url, src.saml_fingerprint, src.jit, sqlc.arg(default_role), src.enforce,
       src.domains, sqlc.arg(now)
FROM sso_settings AS src WHERE src.org_id = sqlc.arg(from_org);

-- name: GetSSOSettings :one
SELECT * FROM sso_settings WHERE org_id = ?;

-- name: CreateMailSettings :exec
INSERT INTO mail_settings (org_id, enabled, host, port, security, username, password, password_last4, password_set_at, from_address, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetMailSettings :one
SELECT * FROM mail_settings WHERE org_id = ?;

-- name: GetInstanceMailSettings :one
-- For people who are not signed in. Links to set a new password open any account of the hub,
-- so only the server of the organization that takes care of the hub may carry them.
SELECT * FROM mail_settings WHERE org_id = (SELECT orgs.id FROM orgs WHERE orgs.state = 'active' ORDER BY orgs.created_at, orgs.id LIMIT 1);

-- name: GetRetention :one
SELECT * FROM org_retention WHERE org_id = ?;

-- name: CreateRetention :exec
INSERT INTO org_retention (org_id, metrics_days, logs_days, traces_days, updated_at) VALUES (?, ?, ?, ?, ?);

-- name: CreateAISettings :exec
INSERT INTO ai_settings (org_id, enabled, model_provider, model_id, fast_provider, fast_model_id, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: CreateAIProvider :exec
INSERT INTO ai_providers (id, org_id, provider, base_url, api_key, api_key_last4, api_key_set_at, added_by, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateRetention :exec
UPDATE org_retention
SET metrics_days = ?, logs_days = ?, traces_days = ?, downsample_enabled = ?, downsample_after_days = ?, downsample_step = ?, updated_at = ?, version = version + 1
WHERE org_id = ?;

-- name: UpdateMailSettings :exec
UPDATE mail_settings
SET enabled = ?, host = ?, port = ?, security = ?, username = ?, password = ?, password_last4 = ?, password_set_at = ?,
    from_address = ?, last_test = ?, updated_at = ?, version = version + 1
WHERE org_id = ?;

-- name: SetMailTest :exec
UPDATE mail_settings SET last_test = ? WHERE org_id = ?;
