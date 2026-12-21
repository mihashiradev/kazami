-- Projects, roles of an organization and signing in through identity providers.

-- +goose Up
ALTER TABLE roles ADD COLUMN description TEXT NOT NULL DEFAULT '';
CREATE INDEX roles_org ON roles (org_id);

ALTER TABLE org_members ADD COLUMN disabled_at INTEGER;

CREATE TABLE projects (
    org_id         TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    id             TEXT NOT NULL,
    -- Name of the directory with the data. Unlike id, it is never used again.
    store_id       TEXT NOT NULL UNIQUE,
    name           TEXT NOT NULL,
    letter         TEXT NOT NULL,
    tint           TEXT NOT NULL CHECK (tint IN ('blue', 'green', 'orange', 'ink')),
    description    TEXT NOT NULL DEFAULT '',
    -- NULL means the retention of the organization.
    retention_days INTEGER CHECK (retention_days IN (7, 14, 30, 90, 180)),
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL,
    version        INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (org_id, id)
) STRICT;

-- Leaving the organization also takes a person out of its projects.
CREATE TABLE project_members (
    org_id     TEXT NOT NULL,
    project_id TEXT NOT NULL,
    user_id    TEXT NOT NULL,
    role       TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'editor', 'viewer')),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, project_id, user_id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, user_id) REFERENCES org_members (org_id, user_id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX project_members_user ON project_members (user_id, org_id);

CREATE TABLE sso_group_mappings (
    org_id     TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    group_name TEXT NOT NULL,
    role_id    TEXT NOT NULL REFERENCES roles (id),
    position   INTEGER NOT NULL,
    PRIMARY KEY (org_id, group_name)
) STRICT, WITHOUT ROWID;

-- An account of an identity provider. It belongs to the organization that set the provider up:
-- another organization may claim the same issuer, but it must not get into the same accounts.
DROP INDEX users_sso;
ALTER TABLE users DROP COLUMN sso_issuer;
ALTER TABLE users DROP COLUMN sso_subject;
CREATE TABLE sso_identities (
    org_id       TEXT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    protocol     TEXT NOT NULL CHECK (protocol IN ('oidc', 'saml')),
    issuer       TEXT NOT NULL,
    subject      TEXT NOT NULL,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The person proved with a password that both accounts are theirs.
    confirmed    INTEGER NOT NULL DEFAULT 0 CHECK (confirmed IN (0, 1)),
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER NOT NULL,
    PRIMARY KEY (org_id, protocol, issuer, subject)
) STRICT, WITHOUT ROWID;
CREATE INDEX sso_identities_user ON sso_identities (user_id, org_id);

-- The hub makes the only entity ID it needs from its public address.
ALTER TABLE sso_settings DROP COLUMN saml_entity_id;

-- Finished sign-ins: each works only once, so a used answer of a provider is worthless.
CREATE TABLE sso_used (
    id_hash    BLOB PRIMARY KEY,
    expires_at INTEGER NOT NULL
) STRICT, WITHOUT ROWID;
