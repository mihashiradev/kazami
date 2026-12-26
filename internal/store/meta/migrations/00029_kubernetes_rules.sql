-- Alerts tell why something has failed, and there are more ready rules for clusters.

-- +goose Up
-- The reason and the last line of the log at the moment of the alert, a JSON object. Empty if nobody knows.
ALTER TABLE alerts ADD COLUMN cause TEXT NOT NULL DEFAULT '';
-- Whether the organization has got the rules that came with Kubernetes.
ALTER TABLE orgs ADD COLUMN kubernetes_ready INTEGER NOT NULL DEFAULT 0;
-- One trouble gives one alert. A rule that people have changed stays as they made it.
UPDATE alert_rules
SET query = 'cluster_service_replicas_desired - cluster_service_replicas_running unless cluster_service_waiting > 0 unless cluster_service_image_errors > 0 unless cluster_service_failures > 2 unless on (project, service) increase(container_restarts_total[15m]) > 2 unless on (project, service) container_health_ok == 0'
WHERE template = 'cluster/service'
    AND query = 'cluster_service_replicas_desired - cluster_service_replicas_running unless cluster_service_waiting > 0 unless cluster_service_failures > 2';

-- +goose Down
ALTER TABLE orgs DROP COLUMN kubernetes_ready;
ALTER TABLE alerts DROP COLUMN cause;
