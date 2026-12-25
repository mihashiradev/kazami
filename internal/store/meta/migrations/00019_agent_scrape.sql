-- Targets that an agent reads: programs that only their machine can reach.

-- +goose Up
-- NULL means that the hub reads the target itself.
ALTER TABLE scrape_targets ADD COLUMN host_id TEXT;
-- A container of the host, or "project/service" for all containers of a service. Empty if the url is an address.
ALTER TABLE scrape_targets ADD COLUMN container TEXT NOT NULL DEFAULT '';
-- The target comes from labels of a container, so they decide its address.
ALTER TABLE scrape_targets ADD COLUMN labeled INTEGER NOT NULL DEFAULT 0;
-- Why the last reading of an agent failed, see agentproto. The detail is in last_error.
ALTER TABLE scrape_targets ADD COLUMN last_code TEXT NOT NULL DEFAULT '';
CREATE INDEX scrape_targets_host ON scrape_targets (org_id, host_id) WHERE host_id IS NOT NULL;
-- on or off: whether the agent reads targets. Empty if it is too old for that.
ALTER TABLE hosts ADD COLUMN scrape TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE hosts DROP COLUMN scrape;
DROP INDEX scrape_targets_host;
ALTER TABLE scrape_targets DROP COLUMN last_code;
ALTER TABLE scrape_targets DROP COLUMN labeled;
ALTER TABLE scrape_targets DROP COLUMN container;
ALTER TABLE scrape_targets DROP COLUMN host_id;
