-- Checks of sites and other addresses may be turned off for the whole hub, like traces.

-- +goose Up
ALTER TABLE instance ADD COLUMN checks INTEGER NOT NULL DEFAULT 1 CHECK (checks IN (0, 1));

-- +goose Down
ALTER TABLE instance DROP COLUMN checks;
