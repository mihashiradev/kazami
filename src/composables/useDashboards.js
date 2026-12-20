import { reactive, watch } from 'vue'
import {
  Activity,
  Bell,
  Boxes,
  ChartColumnBig,
  ChartSpline,
  Cloud,
  Container,
  Cpu,
  Database,
  Flame,
  Globe,
  HardDrive,
  LayoutDashboard,
  MemoryStick,
  Network,
  Rocket,
  ScrollText,
  Send,
  Server,
  ShieldCheck,
  Users,
  Workflow,
  Zap,
} from 'lucide-vue-next'
import { t } from '@/i18n'

// Dashboards: the list, favorites and widgets. Kept in localStorage of this browser;
// when there is a hub, the same object will go to its API with no change of shape.

export const DASH_ICONS = {
  dashboard: LayoutDashboard,
  activity: Activity,
  server: Server,
  database: Database,
  container: Container,
  boxes: Boxes,
  cpu: Cpu,
  memory: MemoryStick,
  disk: HardDrive,
  network: Network,
  globe: Globe,
  cloud: Cloud,
  workflow: Workflow,
  logs: ScrollText,
  bell: Bell,
  chart: ChartSpline,
  bars: ChartColumnBig,
  rocket: Rocket,
  shield: ShieldCheck,
  flame: Flame,
  zap: Zap,
  users: Users,
  send: Send,
}

// Colors from the app palette: chart series, statuses, project tones
export const DASH_COLORS = [
  { key: 'ink', value: '#17191c', label: t('dashboards.color.ink') },
  { key: 'navy', value: '#2f5f9e', label: t('dashboards.color.navy') },
  { key: 'blue', value: '#4f8fe6', label: t('dashboards.color.blue') },
  { key: 'teal', value: '#3a9fb5', label: t('dashboards.color.teal') },
  { key: 'green', value: '#5a9a6b', label: t('dashboards.color.green') },
  { key: 'mint', value: '#5cb87a', label: t('dashboards.color.mint') },
  { key: 'purple', value: '#a596ee', label: t('dashboards.color.purple') },
  { key: 'violet', value: '#8a63c9', label: t('dashboards.color.violet') },
  { key: 'orange', value: '#e0905f', label: t('dashboards.color.orange') },
  { key: 'amber', value: '#d4892a', label: t('dashboards.color.amber') },
  { key: 'red', value: '#cc4a36', label: t('dashboards.color.red') },
  { key: 'gray', value: '#8b8e96', label: t('dashboards.color.gray') },
]
export const colorValue = (key) => DASH_COLORS.find((c) => c.key === key)?.value ?? DASH_COLORS[0].value

let seq = 0
export const uid = (p = 'w') => `${p}${Date.now().toString(36)}${(++seq).toString(36)}${Math.random().toString(36).slice(2, 5)}`

// ——— Widget templates for starter dashboards ———
const q = (expr, legend = '') => ({ expr, legend })
const promql = (...queries) => ({ mode: 'promql', queries })
const W = (type, title, w, h, data, options = {}) => ({ id: uid(), type, title, description: '', w, h, data, options })

const THR_PCT = { warn: 80, crit: 90, mode: 'above' }

function seeds() {
  const now = Date.now()
  return [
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
      variables: [{ name: 'host', label: t('dashboards.varSource.host'), source: 'host', default: 'worker-01' }],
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
  ]
}

// ——— Storage ———
const KEY = 'kazami:dashboards:v1'

function load() {
  try {
    const raw = window.localStorage.getItem(KEY)
    if (raw) return JSON.parse(raw)
  } catch {
    /* corrupted data: start from the initial dashboards */
  }
  return seeds()
}

const state = reactive({ list: load() })
watch(
  () => state.list,
  (list) => {
    try {
      window.localStorage.setItem(KEY, JSON.stringify(list))
    } catch {
      /* no space or access: changes live until reload */
    }
  },
  { deep: true },
)

const touch = (d) => (d.updatedAt = Date.now())

export function useDashboards() {
  return {
    list: state.list,
    find: (id) => state.list.find((d) => d.id === id) ?? null,
    favorites: () => state.list.filter((d) => d.favorite),

    create(fields) {
      const d = {
        id: uid('d'),
        title: t('dashboards.newTitle'),
        description: '',
        tags: [],
        icon: 'dashboard',
        color: 'navy',
        favorite: false,
        variables: [],
        widgets: [],
        ...fields,
        createdAt: Date.now(),
        updatedAt: Date.now(),
      }
      state.list.unshift(d)
      return d
    },
    update(d, fields) {
      Object.assign(d, fields)
      touch(d)
    },
    remove(id) {
      const i = state.list.findIndex((d) => d.id === id)
      if (i >= 0) state.list.splice(i, 1)
    },
    duplicate(d) {
      const copy = JSON.parse(JSON.stringify(d))
      copy.id = uid('d')
      copy.title = t('dashboards.copyOf', { title: d.title })
      copy.favorite = false
      copy.createdAt = copy.updatedAt = Date.now()
      copy.widgets.forEach((w) => (w.id = uid()))
      state.list.unshift(copy)
      return copy
    },
    toggleFavorite(d) {
      d.favorite = !d.favorite
    },

    saveWidget(d, widget) {
      const i = d.widgets.findIndex((w) => w.id === widget.id)
      if (i >= 0) d.widgets.splice(i, 1, widget)
      else d.widgets.push(widget)
      touch(d)
    },
    removeWidget(d, id) {
      const i = d.widgets.findIndex((w) => w.id === id)
      if (i >= 0) d.widgets.splice(i, 1)
      touch(d)
    },
    duplicateWidget(d, w) {
      const copy = { ...JSON.parse(JSON.stringify(w)), id: uid(), title: t('dashboards.copyOf', { title: w.title }) }
      d.widgets.splice(d.widgets.indexOf(w) + 1, 0, copy)
      touch(d)
    },
    moveWidget(d, fromId, toId) {
      const from = d.widgets.findIndex((w) => w.id === fromId)
      const to = d.widgets.findIndex((w) => w.id === toId)
      if (from < 0 || to < 0 || from === to) return
      const [w] = d.widgets.splice(from, 1)
      d.widgets.splice(to, 0, w)
      touch(d)
    },
    resetToSeeds() {
      state.list.splice(0, state.list.length, ...seeds())
    },
  }
}
