-- +goose Up
-- The organization whose identity provider let the person in: only that organization trusts it.
ALTER TABLE sessions ADD COLUMN sso_org TEXT;
-- It is not known for earlier sessions, so these people sign in once more.
DELETE FROM sessions WHERE method = 'sso';

-- +goose Down
ALTER TABLE sessions DROP COLUMN sso_org;
