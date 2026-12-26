-- Traces of requests: how long they live, and whether the hub takes them at all.

-- +goose Up
-- For the whole hub. Traces that are stored already live out their term when it is turned off.
ALTER TABLE instance ADD COLUMN traces INTEGER NOT NULL DEFAULT 1 CHECK (traces IN (0, 1));
ALTER TABLE org_retention ADD COLUMN traces_days INTEGER NOT NULL DEFAULT 7;
-- They are large and soon out of date, so backups do not have them unless somebody asks.
ALTER TABLE backup_settings ADD COLUMN traces INTEGER NOT NULL DEFAULT 0 CHECK (traces IN (0, 1));

-- +goose Down
ALTER TABLE backup_settings DROP COLUMN traces;
ALTER TABLE org_retention DROP COLUMN traces_days;
ALTER TABLE instance DROP COLUMN traces;
