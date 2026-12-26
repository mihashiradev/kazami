-- +goose Up
-- There are more languages now, and the code knows them all. SQLite cannot change a CHECK, but a new
-- column can take the place of the old one.
ALTER TABLE users ADD COLUMN language TEXT NOT NULL DEFAULT 'en';
UPDATE users SET language = lang;
ALTER TABLE users DROP COLUMN lang;
ALTER TABLE users RENAME COLUMN language TO lang;

ALTER TABLE channels ADD COLUMN language TEXT NOT NULL DEFAULT 'en';
UPDATE channels SET language = lang;
ALTER TABLE channels DROP COLUMN lang;
ALTER TABLE channels RENAME COLUMN language TO lang;

-- +goose Down
SELECT 1;
