-- +goose Up
-- The agent was started with the permission to start and stop containers.
ALTER TABLE hosts ADD COLUMN actions INTEGER NOT NULL DEFAULT 0;
-- A task of a Swarm service.
ALTER TABLE containers ADD COLUMN swarm INTEGER NOT NULL DEFAULT 0;
-- The owner has forbidden to start and stop it with a label.
ALTER TABLE containers ADD COLUMN locked INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE containers DROP COLUMN locked;
ALTER TABLE containers DROP COLUMN swarm;
ALTER TABLE hosts DROP COLUMN actions;
