-- Master key, setup wizard, people, organizations, sessions, tokens, settings and audit.
-- Time is unix milliseconds in UTC. Ids are ULIDs. JSON columns hold valid JSON.

-- +goose Up
ALTER TABLE instance ADD COLUMN key_check BLOB;
ALTER TABLE instance ADD COLUMN key_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE instance ADD COLUMN default_tz TEXT NOT NULL DEFAULT 'UTC';
ALTER TABLE instance ADD COLUMN setup_code_hash BLOB;
ALTER TABLE instance ADD COLUMN setup_code_expires_at INTEGER;

-- Token keys from before master key rotations, sealed with the current key.
CREATE TABLE retired_keys (
    key_id     INTEGER PRIMARY KEY,
    token_key  BLOB NOT NULL,
    retired_at INTEGER NOT NULL
) STRICT;

CREATE TABLE setup_tokens (
    token_hash BLOB PRIMARY KEY,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE TABLE orgs (
    id            TEXT PRIMARY KEY,
    slug          TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    tint          TEXT NOT NULL DEFAULT 'blue' CHECK (tint IN ('blue', 'green', 'orange', 'ink')),
    timezone      TEXT NOT NULL DEFAULT 'UTC',
    week_start    INTEGER NOT NULL DEFAULT 1 CHECK (week_start IN (0, 1)),
    time_format   TEXT NOT NULL DEFAULT '24' CHECK (time_format IN ('24', '12')),
    contact_email TEXT NOT NULL DEFAULT '',
    copied_from   TEXT,
    state         TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'deleting')),
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    version       INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE users (
    id                  TEXT PRIMARY KEY,
    email               TEXT NOT NULL UNIQUE CHECK (email = lower(email)),
    name                TEXT NOT NULL,
    title               TEXT NOT NULL DEFAULT '',
    telegram            TEXT NOT NULL DEFAULT '',
    avatar              BLOB,
    lang                TEXT NOT NULL DEFAULT 'ru' CHECK (lang IN ('ru', 'uk', 'en')),
    auth                TEXT NOT NULL DEFAULT 'password' CHECK (auth IN ('password', 'sso')),
    sso_issuer          TEXT,
    sso_subject         TEXT,
    password_hash       TEXT,
    password_changed_at INTEGER,
    mfa_enabled         INTEGER NOT NULL DEFAULT 0 CHECK (mfa_enabled IN (0, 1)),
    mfa_secret          BLOB,
    mfa_pending_secret  BLOB,
    mfa_last_step       INTEGER NOT NULL DEFAULT 0,
    recovery_hashes     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(recovery_hashes)),
    status              TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    disabled_at         INTEGER,
    last_seen_at        INTEGER,
    current_org_id      TEXT REFERENCES orgs (id) ON DELETE SET NULL,
    created_at          INTEGER NOT NULL,
    updated_at          INTEGER NOT NULL,
    version             INTEGER NOT NULL DEFAULT 1
) STRICT;
CREATE UNIQUE INDEX users_sso ON users (sso_issuer, sso_subject) WHERE sso_subject IS NOT NULL;

-- System roles have no organization; their permissions live in the code (internal/authz).
CREATE TABLE roles (
    id         TEXT PRIMARY KEY,
    org_id     TEXT REFERENCES orgs (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    perms      TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(perms)),
    system     INTEGER NOT NULL DEFAULT 0 CHECK (system IN (0, 1)),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    version    INTEGER NOT NULL DEFAULT 1,
    CHECK ((system = 1) = (org_id IS NULL))
) STRICT;
INSERT INTO roles (id, name, system, created_at, updated_at) VALUES
    ('owner', 'owner', 1, unixepoch() * 1000, unixepoch() * 1000),
    ('admin', 'admin', 1, unixepoch() * 1000, unixepoch() * 1000),
    ('editor', 'editor', 1, unixepoch() * 1000, unixepoch() * 1000),
    ('viewer', 'viewer', 1, unixepoch() * 1000, unixepoch() * 1000);

CREATE TABLE org_members (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id    TEXT NOT NULL REFERENCES roles (id),
    status     TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    invited_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    invited_at INTEGER,
    joined_at  INTEGER NOT NULL,
    PRIMARY KEY (org_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX org_members_user ON org_members (user_id);

CREATE TABLE invites (
    id          TEXT PRIMARY KEY,
    org_id      TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    email       TEXT NOT NULL CHECK (email = lower(email)),
    role_id     TEXT NOT NULL REFERENCES roles (id),
    projects    TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(projects)),
    token_hash  BLOB NOT NULL UNIQUE,
    expires_at  INTEGER NOT NULL,
    invited_by  TEXT REFERENCES users (id) ON DELETE SET NULL,
    accepted_at INTEGER,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
) STRICT;
CREATE UNIQUE INDEX invites_pending ON invites (org_id, email) WHERE accepted_at IS NULL;

CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   BLOB NOT NULL UNIQUE,
    key_id       INTEGER NOT NULL,
    method       TEXT NOT NULL DEFAULT 'password' CHECK (method IN ('password', 'sso')),
    remember     INTEGER NOT NULL CHECK (remember IN (0, 1)),
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL,
    ip           TEXT NOT NULL,
    user_agent   TEXT NOT NULL,
    device       TEXT NOT NULL,
    place        TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX sessions_user ON sessions (user_id);

-- The password was right, the second factor is still needed.
CREATE TABLE mfa_challenges (
    token_hash BLOB PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    remember   INTEGER NOT NULL CHECK (remember IN (0, 1)),
    attempts   INTEGER NOT NULL DEFAULT 0,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE TABLE password_resets (
    token_hash BLOB PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE TABLE api_tokens (
    id           TEXT PRIMARY KEY,
    org_id       TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    scope        TEXT NOT NULL CHECK (scope IN ('read', 'write', 'admin')),
    prefix       TEXT NOT NULL,
    token_hash   BLOB NOT NULL UNIQUE,
    key_id       INTEGER NOT NULL,
    created_by   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    expires_at   INTEGER,
    last_used_at INTEGER,
    last_used_ip TEXT NOT NULL DEFAULT '',
    revoked_at   INTEGER
) STRICT;
CREATE INDEX api_tokens_org ON api_tokens (org_id, id);

CREATE TABLE user_prefs (
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    value      TEXT NOT NULL CHECK (json_valid(value)),
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, key)
) STRICT, WITHOUT ROWID;

CREATE TABLE security_settings (
    org_id         TEXT PRIMARY KEY REFERENCES orgs (id) ON DELETE CASCADE,
    password_login INTEGER NOT NULL DEFAULT 1 CHECK (password_login IN (0, 1)),
    password_min   INTEGER NOT NULL DEFAULT 12 CHECK (password_min BETWEEN 8 AND 64),
    mfa            TEXT NOT NULL DEFAULT 'off' CHECK (mfa IN ('off', 'admins', 'all')),
    session_hours  INTEGER NOT NULL DEFAULT 12,
    idle_minutes   INTEGER NOT NULL DEFAULT 60,
    ip_allowlist   TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(ip_allowlist)),
    audit_days     INTEGER NOT NULL DEFAULT 365,
    updated_at     INTEGER NOT NULL,
    version        INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE sso_settings (
    org_id            TEXT PRIMARY KEY REFERENCES orgs (id) ON DELETE CASCADE,
    enabled           INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    protocol          TEXT NOT NULL DEFAULT 'oidc' CHECK (protocol IN ('oidc', 'saml')),
    provider          TEXT NOT NULL DEFAULT 'keycloak',
    issuer            TEXT NOT NULL DEFAULT '',
    client_id         TEXT NOT NULL DEFAULT '',
    secret            BLOB,
    secret_last4      TEXT NOT NULL DEFAULT '',
    secret_set_at     INTEGER,
    scopes            TEXT NOT NULL DEFAULT '["openid","profile","email","groups"]' CHECK (json_valid(scopes)),
    claim_email       TEXT NOT NULL DEFAULT 'email',
    claim_name        TEXT NOT NULL DEFAULT 'name',
    claim_groups      TEXT NOT NULL DEFAULT 'groups',
    saml_metadata_url TEXT NOT NULL DEFAULT '',
    saml_entity_id    TEXT NOT NULL DEFAULT '',
    saml_fingerprint  TEXT NOT NULL DEFAULT '',
    jit               INTEGER NOT NULL DEFAULT 1 CHECK (jit IN (0, 1)),
    default_role      TEXT NOT NULL DEFAULT 'viewer' REFERENCES roles (id),
    enforce           INTEGER NOT NULL DEFAULT 0 CHECK (enforce IN (0, 1)),
    domains           TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(domains)),
    last_test         TEXT CHECK (last_test IS NULL OR json_valid(last_test)),
    updated_at        INTEGER NOT NULL,
    version           INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE mail_settings (
    org_id          TEXT PRIMARY KEY REFERENCES orgs (id) ON DELETE CASCADE,
    enabled         INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    host            TEXT NOT NULL DEFAULT '',
    port            INTEGER NOT NULL DEFAULT 587 CHECK (port BETWEEN 1 AND 65535),
    security        TEXT NOT NULL DEFAULT 'starttls' CHECK (security IN ('starttls', 'tls', 'none')),
    username        TEXT NOT NULL DEFAULT '',
    password        BLOB,
    password_last4  TEXT NOT NULL DEFAULT '',
    password_set_at INTEGER,
    from_address    TEXT NOT NULL DEFAULT '',
    last_test       TEXT CHECK (last_test IS NULL OR json_valid(last_test)),
    updated_at      INTEGER NOT NULL,
    version         INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE org_retention (
    org_id                TEXT PRIMARY KEY REFERENCES orgs (id) ON DELETE CASCADE,
    metrics_days          INTEGER NOT NULL,
    logs_days             INTEGER NOT NULL,
    downsample_enabled    INTEGER NOT NULL DEFAULT 1 CHECK (downsample_enabled IN (0, 1)),
    downsample_after_days INTEGER NOT NULL DEFAULT 7,
    downsample_step       TEXT NOT NULL DEFAULT '5m' CHECK (downsample_step IN ('5m', '1h')),
    updated_at            INTEGER NOT NULL,
    version               INTEGER NOT NULL DEFAULT 1
) STRICT;

-- Backups cover the whole instance, so there is one row.
CREATE TABLE backup_settings (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    enabled       INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    schedule      TEXT NOT NULL DEFAULT 'daily' CHECK (schedule IN ('daily', 'weekly')),
    time          TEXT NOT NULL DEFAULT '03:00',
    timezone      TEXT NOT NULL DEFAULT 'UTC',
    keep          INTEGER NOT NULL DEFAULT 14,
    provider      TEXT NOT NULL DEFAULT 'aws' CHECK (provider IN ('aws', 'r2', 's3')),
    config        TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(config)),
    secret        BLOB,
    secret_last4  TEXT NOT NULL DEFAULT '',
    secret_set_at INTEGER,
    last_test     TEXT CHECK (last_test IS NULL OR json_valid(last_test)),
    updated_at    INTEGER NOT NULL,
    version       INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE ai_settings (
    org_id         TEXT PRIMARY KEY REFERENCES orgs (id) ON DELETE CASCADE,
    enabled        INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    model_provider TEXT NOT NULL DEFAULT '',
    model_id       TEXT NOT NULL DEFAULT '',
    fast_provider  TEXT NOT NULL DEFAULT '',
    fast_model_id  TEXT NOT NULL DEFAULT '',
    updated_at     INTEGER NOT NULL,
    version        INTEGER NOT NULL DEFAULT 1
) STRICT;

CREATE TABLE ai_providers (
    id           TEXT PRIMARY KEY,
    org_id       TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    provider     TEXT NOT NULL CHECK (provider IN ('anthropic', 'openai', 'google', 'local')),
    base_url     TEXT NOT NULL DEFAULT '',
    api_key      BLOB,
    api_key_last4 TEXT NOT NULL DEFAULT '',
    api_key_set_at INTEGER,
    added_by     TEXT REFERENCES users (id) ON DELETE SET NULL,
    updated_at   INTEGER NOT NULL,
    version      INTEGER NOT NULL DEFAULT 1,
    UNIQUE (org_id, provider)
) STRICT;

-- Names are copied: the log must stay readable after a user is removed.
CREATE TABLE audit_log (
    id          TEXT PRIMARY KEY,
    org_id      TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    at          INTEGER NOT NULL,
    actor_kind  TEXT NOT NULL CHECK (actor_kind IN ('user', 'token', 'system')),
    actor_id    TEXT,
    actor_name  TEXT NOT NULL DEFAULT '',
    ip          TEXT NOT NULL DEFAULT '',
    action      TEXT NOT NULL,
    target_kind TEXT NOT NULL DEFAULT '',
    target_id   TEXT NOT NULL DEFAULT '',
    target_name TEXT NOT NULL DEFAULT '',
    params      TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(params)),
    diff        TEXT CHECK (diff IS NULL OR json_valid(diff))
) STRICT;
CREATE INDEX audit_log_org ON audit_log (org_id, id);
CREATE INDEX audit_log_at ON audit_log (org_id, at);
