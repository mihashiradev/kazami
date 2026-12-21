-- +goose Up
-- What the agent of a host collects; people choose it in the UI.
ALTER TABLE hosts ADD COLUMN logs_containers INTEGER NOT NULL DEFAULT 1;
ALTER TABLE hosts ADD COLUMN logs_system INTEGER NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE hosts DROP COLUMN logs_system;
ALTER TABLE hosts DROP COLUMN logs_containers;
