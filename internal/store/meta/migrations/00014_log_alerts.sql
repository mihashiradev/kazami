-- +goose Up
-- A rule looks either at metrics or at new lines of logs.
ALTER TABLE alert_rules ADD COLUMN kind TEXT NOT NULL DEFAULT 'metric' CHECK (kind IN ('metric', 'log'));
-- For rules on logs: JSON of logwatch.Cond. The number of lines is in threshold.
ALTER TABLE alert_rules ADD COLUMN log TEXT NOT NULL DEFAULT '';
-- The line that has raised the alert, JSON of alerting.Line.
ALTER TABLE alerts ADD COLUMN line TEXT NOT NULL DEFAULT '';

-- +goose Down
DELETE FROM alerts WHERE rule_id IN (SELECT id FROM alert_rules WHERE kind = 'log');
DELETE FROM alert_rules WHERE kind = 'log';
ALTER TABLE alerts DROP COLUMN line;
ALTER TABLE alert_rules DROP COLUMN log;
ALTER TABLE alert_rules DROP COLUMN kind;
