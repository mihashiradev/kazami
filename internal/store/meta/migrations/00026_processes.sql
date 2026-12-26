-- +goose Up
-- on, args or off: what the agent collects about processes. Empty if it is too old.
ALTER TABLE hosts ADD COLUMN processes TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE hosts DROP COLUMN processes;
