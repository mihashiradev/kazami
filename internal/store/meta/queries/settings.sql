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

-- name: GetSSOSettings :one
SELECT * FROM sso_settings WHERE org_id = ?;

-- name: CreateMailSettings :exec
INSERT INTO mail_settings (org_id, enabled, host, port, security, username, password, password_last4, password_set_at, from_address, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetMailSettings :one
SELECT * FROM mail_settings WHERE org_id = ?;

-- name: GetInstanceMailSettings :one
-- The first organization with a mail server: used for people who are not signed in.
SELECT mail_settings.* FROM mail_settings JOIN orgs ON orgs.id = mail_settings.org_id
WHERE mail_settings.enabled = 1 AND orgs.state = 'active'
ORDER BY orgs.created_at LIMIT 1;

-- name: CreateRetention :exec
INSERT INTO org_retention (org_id, metrics_days, logs_days, updated_at) VALUES (?, ?, ?, ?);

-- name: CreateAISettings :exec
INSERT INTO ai_settings (org_id, enabled, model_provider, model_id, fast_provider, fast_model_id, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: CreateAIProvider :exec
INSERT INTO ai_providers (id, org_id, provider, base_url, api_key, api_key_last4, api_key_set_at, added_by, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);
