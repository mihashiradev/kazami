// Demo dashboards and queries of ready metrics: in the demo the browser itself runs them
import { presetById } from '@/lib/dashboards/widgets'
import { uid } from '@/lib/dashboards/look'
import { t } from '@/i18n'
import { only } from '@/data/amountMock'
import { HOSTS } from './mock'

// ——— Widget templates for starter dashboards ———
const q = (expr, legend = '') => ({ expr, legend })
const promql = (...queries) => ({ mode: 'promql', queries })
const W = (type, title, w, h, data, options = {}) => ({ id: uid(), type, title, description: '', w, h, data, options })

const THR_PCT = { warn: 80, crit: 90, mode: 'above' }

export function seeds() {
  const now = Date.now()
  return only([
    {
      id: 'postgres',
      title: 'Postgres · db-01',
      description: t('dashboards.seed.postgres.description'),
      tags: ['postgres', 'prod'],
      icon: 'database',
      color: 'purple',
      favorite: true,
      createdAt: now - 20 * 86400000,
      updatedAt: now - 3 * 3600000,
      variables: [],
      widgets: [
        W('stat', t('dashboards.seed.postgres.disk'), 3, 2, promql(q('host_disk_usage_percent{host="db-01", mount="/"}')), { thresholds: THR_PCT, sparkline: true }),
        W('stat', t('dashboards.seed.memory'), 3, 2, promql(q('host_memory_usage_percent{host="db-01"}')), { thresholds: THR_PCT, sparkline: true }),
        W('gauge', 'CPU', 3, 2, promql(q('host_cpu_usage_percent{host="db-01"}')), { thresholds: { warn: 75, crit: 90, mode: 'above' } }),
        W('stat', t('dashboards.seed.containersUp'), 3, 2, promql(q('sum(container_up{host="db-01"})')), { decimals: 0, thresholds: { warn: 2, crit: 1, mode: 'below' } }),
        W('timeseries', t('dashboards.seed.postgres.cpuMem'), 8, 4, promql(q('host_cpu_usage_percent{host="db-01"}', 'CPU'), q('host_memory_usage_percent{host="db-01"}', t('dashboards.seed.memory'))), {
          style: 'line',
          legend: true,
          thresholds: { warn: null, crit: 90, mode: 'above' },
        }),
        W('text', t('dashboards.seed.postgres.runbook'), 4, 4, { mode: 'text' }, {
          text: t('dashboards.seed.postgres.runbookText'),
        }),
        W('timeseries', t('dashboards.seed.postgres.logLevels'), 6, 3, promql(q('sum by (level) (rate(log_lines_total{host="db-01", level=~"error|warn"}[5m]))', '{{level}}')), {
          style: 'bars',
          legend: true,
        }),
        W('logs', t('dashboards.seed.postgres.journal', { host: 'db-01' }), 6, 3, { mode: 'logs' }, { host: 'db-01', levels: ['warn', 'error'], text: '', limit: 50 }),
      ],
    },
    {
      id: 'prod-overview',
      title: t('dashboards.seed.prod.title'),
      description: t('dashboards.seed.prod.description'),
      tags: ['prod', t('dashboards.seed.tag.overview')],
      icon: 'activity',
      color: 'navy',
      favorite: true,
      createdAt: now - 30 * 86400000,
      updatedAt: now - 26 * 3600000,
      variables: [],
      widgets: [
        W('stat', t('dashboards.preset.host_up'), 3, 2, promql(q('sum(host_up{project="prod"})')), { thresholds: { warn: 5, crit: 4, mode: 'below' }, decimals: 0 }),
        W('stat', t('dashboards.seed.containersUp'), 3, 2, promql(q('sum(container_up{project="prod"})')), { decimals: 0, sparkline: true }),
        W('stat', t('dashboards.seed.prod.errorsPerMin'), 3, 2, promql(q('sum(rate(log_lines_total{project="prod", level="error"}[5m])) * 60')), {
          thresholds: { warn: 3, crit: 10, mode: 'above' },
          sparkline: true,
          decimals: 1,
        }),
        W('gauge', t('dashboards.seed.prod.avgCpu'), 3, 2, promql(q('avg(host_cpu_usage_percent{project="prod"})')), { thresholds: { warn: 70, crit: 85, mode: 'above' } }),
        W('statusgrid', t('dashboards.seed.prod.cpuByHost'), 6, 3, promql(q('host_cpu_usage_percent{project="prod"}', '{{host}}')), { thresholds: { warn: 75, crit: 90, mode: 'above' } }),
        W('alerts', t('dashboards.seed.prod.activeAlerts'), 6, 3, { mode: 'alerts' }, { state: 'all', project: 'prod' }),
        W('timeseries', t('dashboards.seed.prod.cpuByHost'), 8, 4, promql(q('host_cpu_usage_percent{project="prod"}', '{{host}}')), { style: 'area', legend: true }),
        W('pie', t('dashboards.preset.host_net'), 4, 4, promql(q('sum by (host) (rate(host_network_receive_bytes_total{project="prod"}[5m]))', '{{host}}')), {}),
        W('bargauge', t('dashboards.seed.prod.ctrByMem'), 6, 4, promql(q('topk(8, container_memory_rss_bytes{project="prod"})', '{{host}} · {{container}}')), { limit: 8 }),
        W('bargauge', t('logs.demo.errors'), 6, 4, { mode: 'count', count: { query: 'level:error | count by name', project: ['prod'] } }, { limit: 8 }),
        W('timeseries', t('logs.demo.slow'), 6, 4, { mode: 'count', count: { query: '| p95(rt) by name', project: ['prod'] } }, { style: 'line', legend: true, unit: 'seconds' }),
        W('table', t('dashboards.seed.prod.disks'), 6, 4, promql(q('host_disk_usage_percent{project="prod"}', '{{host}} {{mount}}')), { thresholds: THR_PCT, sparkline: true }),
      ],
    },
    {
      id: 'host',
      title: t('dashboards.seed.host.title'),
      description: t('dashboards.seed.host.description'),
      tags: [t('dashboards.seed.tag.hosts'), t('dashboards.seed.tag.template')],
      icon: 'server',
      color: 'teal',
      favorite: false,
      createdAt: now - 12 * 86400000,
      updatedAt: now - 2 * 86400000,
      variables: [{ name: 'host', label: t('dashboards.varSource.host'), source: 'host', default: HOSTS.some((h) => h.id === 'worker-01') ? 'worker-01' : HOSTS[0]?.id }],
      widgets: [
        W('gauge', 'CPU', 3, 3, promql(q('host_cpu_usage_percent{host=~"$host"}')), { thresholds: { warn: 75, crit: 90, mode: 'above' } }),
        W('gauge', t('dashboards.seed.memory'), 3, 3, promql(q('host_memory_usage_percent{host=~"$host"}')), { thresholds: THR_PCT }),
        W('bargauge', t('dashboards.seed.host.partitions'), 6, 3, promql(q('host_disk_usage_percent{host=~"$host"}', '{{mount}}')), { thresholds: THR_PCT }),
        W('timeseries', t('dashboards.preset.ctr_cpu'), 8, 4, promql(q('container_cpu_usage_percent{host=~"$host"}', '{{container}}')), { style: 'stacked', legend: true }),
        W('table', t('dashboards.seed.host.memToLimit'), 4, 4, promql(q('container_memory_rss_bytes{host=~"$host"} / container_memory_limit_bytes{host=~"$host"} * 100', '{{container}}')), {
          thresholds: THR_PCT,
          unit: 'percent',
        }),
        W('timeseries', 'Load average', 6, 3, promql(q('host_load1{host=~"$host"}', 'load1'), q('host_cpu_cores{host=~"$host"}', t('dashboards.seed.host.cores'))), { style: 'line', legend: true }),
        W('logs', t('dashboards.seed.host.logs'), 6, 3, { mode: 'logs' }, { host: '$host', levels: ['warn', 'error'], text: '', limit: 50 }),
      ],
    },
    {
      id: 'otlp',
      title: t('metrics.group.otlp'),
      description: t('dashboards.seed.otlp.description'),
      tags: ['otlp', t('dashboards.seed.tag.services')],
      icon: 'workflow',
      color: 'orange',
      favorite: false,
      createdAt: now - 6 * 86400000,
      updatedAt: now - 5 * 3600000,
      variables: [],
      widgets: [
        W('stat', t('dashboards.seed.otlp.rps'), 4, 2, promql(q('sum(rate(http_requests_total[5m]))')), { sparkline: true, decimals: 0 }),
        W('stat', t('dashboards.seed.otlp.share5xx'), 4, 2, promql(q('sum(rate(http_requests_total{code=~"5.."}[5m])) / sum(rate(http_requests_total[5m])) * 100')), {
          unit: 'percent',
          thresholds: { warn: 1, crit: 3, mode: 'above' },
          sparkline: true,
          decimals: 2,
        }),
        W('stat', 'p95 payments', 4, 2, promql(q('http_request_duration_seconds{service="payments"}')), {
          thresholds: { warn: 0.5, crit: 1, mode: 'above' },
          sparkline: true,
        }),
        W('timeseries', t('dashboards.seed.otlp.byService'), 6, 4, promql(q('sum by (service) (rate(http_requests_total[5m]))', '{{service}}')), { style: 'area', legend: true }),
        W('timeseries', t('dashboards.preset.svc_p95'), 6, 4, promql(q('http_request_duration_seconds', '{{service}}')), { style: 'line', legend: true }),
        W('bargauge', t('dashboards.seed.otlp.errorsByService'), 6, 3, promql(q('sum by (service) (rate(http_requests_total{code=~"5.."}[5m]))', '{{service}}')), {}),
        W('logs', t('dashboards.seed.otlp.serviceErrors'), 6, 3, { mode: 'logs' }, { host: '', type: 'service', levels: ['error'], text: '', limit: 50 }),
      ],
    },
  ], { partial: ['postgres'], min: ['host'], empty: [] })
}

// ——— Ready metrics ———
const QUERIES = {
  host_cpu: { metric: 'host_cpu_usage_percent' },
  host_mem: { metric: 'host_memory_usage_percent' },
  host_disk: { metric: 'host_disk_usage_percent' },
  host_load: { expr: (f) => `host_load1${f} / host_cpu_cores${f}` },
  host_net: { metric: 'host_network_receive_bytes_total', counter: true },
  host_gpu: { metric: 'host_gpu_usage_percent' },
  host_up: { metric: 'host_up', agg: 'sum' },
  proc_cpu: { metric: 'host_process_cpu_percent' },
  proc_mem: { metric: 'host_process_memory_bytes' },
  ctr_cpu: { metric: 'container_cpu_usage_percent' },
  ctr_mem: { metric: 'container_memory_rss_bytes' },
  ctr_mem_limit: { expr: (f) => `container_memory_rss_bytes${f} / container_memory_limit_bytes${f} * 100` },
  ctr_restarts: { expr: (f) => `increase(container_restarts_total${f}[1h])` },
  ctr_up: { metric: 'container_up', agg: 'sum' },
  log_errors: { expr: (f) => `rate(log_lines_total${f.replace('}', ', level="error"}') || '{level="error"}'}[5m])` },
  log_levels: { expr: (f) => `sum by (level) (rate(log_lines_total${f}[5m]))` },
  svc_rps: { metric: 'http_requests_total', counter: true },
  svc_5xx: { expr: (f, by) => `sum${by} (rate(http_requests_total${f.replace('}', ', code=~"5.."}') || '{code=~"5.."}'}[5m])) / sum${by} (rate(http_requests_total${f}[5m])) * 100`, ownBy: true },
  svc_p95: { metric: 'http_request_duration_seconds' },
}

/** PromQL for a ready metric with filters and grouping */
export function presetExpr(preset) {
  const p = { ...presetById(preset.id), ...QUERIES[preset.id] }
  const matchers = []
  if (preset.project && preset.project !== 'all' && p.filters.includes('project')) matchers.push(`project="${preset.project}"`)
  if (preset.host && preset.host !== 'all' && p.filters.includes('host')) {
    matchers.push(preset.host.startsWith('$') ? `host=~"${preset.host}"` : `host="${preset.host}"`)
  }
  const f = matchers.length ? `{${matchers.join(', ')}}` : ''
  const split = preset.split ?? 'series'
  const byClause = split === 'by' && preset.by ? ` by (${preset.by})` : ''

  if (p.ownBy) return p.expr(f, split === 'by' && preset.by ? ` by (${preset.by})` : split === 'series' ? ` by (${p.by[0]})` : '')
  let base = p.expr ? p.expr(f) : p.counter ? `rate(${p.metric}${f}[5m])` : `${p.metric}${f}`
  if (p.fixedBy) return base
  const agg = p.agg && split === 'series' ? p.agg : split
  if (agg === 'series') return base
  const op = agg === 'by' ? (p.agg ?? 'sum') : agg
  return byClause ? `${op}${byClause} (${base})` : `${op}(${base})`
}

/** Widget queries: a ready metric turns into one PromQL query */
export function widgetQueries(widget) {
  const d = widget.data
  if (d.mode === 'preset') return [{ expr: presetExpr(d.preset), legend: d.preset.legend ?? '' }]
  if (d.mode === 'promql') return d.queries.filter((q) => q.expr.trim())
  return []
}
