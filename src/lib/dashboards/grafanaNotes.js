// Words for the report on the import from Grafana and on metrics that are not here yet
import { t } from '@/i18n'

/** A note from the hub { code, name, text } → a sentence */
export function grafanaNote({ code, name, text }) {
  if (code === 'fixed' && !text) code = 'fixedEmpty'
  if (code === 'fixed' && text === 'all') code = 'dropped'
  if (['annotations', 'links'].includes(code)) return t(`dashboards.grafana.note.${code}`, Number(text))
  return t(`dashboards.grafana.note.${code}`, { name, text })
}

// Who writes a metric whose name starts like this; own is something similar the Kazami agent already sends
const WRITERS = [
  ['node_', 'node_exporter', 'host_*'],
  ['windows_', 'windows_exporter', ''],
  ['machine_', 'cAdvisor', 'host_*'],
  ['container_', 'cAdvisor', 'container_*'],
  ['kube_', 'kube-state-metrics', 'cluster_*'],
  ['kubelet_', 'kubelet', ''],
  ['pg_', 'postgres_exporter', ''],
  ['mysql_', 'mysqld_exporter', ''],
  ['redis_', 'redis_exporter', ''],
  ['nginx_', 'nginx-prometheus-exporter', ''],
  ['mongodb_', 'mongodb_exporter', ''],
  ['elasticsearch_', 'elasticsearch_exporter', ''],
  ['kafka_', 'kafka_exporter', ''],
  ['rabbitmq_', 'RabbitMQ', ''],
  ['traefik_', 'Traefik', ''],
  ['probe_', 'blackbox_exporter', 'probe_*'],
  ['prometheus_', 'Prometheus', ''],
  ['alertmanager_', 'Alertmanager', ''],
  ['jvm_', 'Micrometer', ''],
  ['process_', '', ''],
  ['go_', '', ''],
]

/** Metric names → groups by who writes them: [{ prefix, writer, own, names }], unknown ones have no writer */
export function byWriter(names) {
  const out = new Map()
  for (const name of names) {
    const [prefix, writer, own] = WRITERS.find(([start]) => name.startsWith(start)) ?? ['', '', '']
    const key = writer ? prefix : ''
    if (!out.has(key)) out.set(key, { prefix: key, writer, own, names: [] })
    out.get(key).names.push(name)
  }
  return [...out.values()].sort((a, b) => !a.writer - !b.writer || b.names.length - a.names.length)
}
