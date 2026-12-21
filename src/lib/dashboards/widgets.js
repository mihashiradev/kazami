// Widget kinds, ready metrics and computing widget data.
import {
  Bell,
  ChartBarBig,
  ChartPie,
  ChartSpline,
  Gauge,
  Hash,
  LayoutGrid,
  ScrollText,
  Table,
  Type,
} from 'lucide-vue-next'
import { localeTag, t } from '@/i18n'
import { HOSTS, PROJECTS } from '@/data/mock'
import { allContainers } from '@/data/containerRowsMock'
import { LOG_SOURCES } from '@/lib/logStore'
import { metricStore } from '@/data/metricsMock'
import { PromqlError, parse } from '@/lib/promql/parse'
import { evaluate } from '@/lib/promql/evaluate'
import { labelString, legendNames, unitFormat, unitOf } from '@/lib/promql/format'

// ——— Kinds ———
// data: where the data comes from: metrics (a ready metric or PromQL), alerts, logs, text
export const WIDGET_TYPES = [
  { type: 'timeseries', label: t('dashboards.type.timeseries.label'), desc: t('dashboards.type.timeseries.desc'), icon: ChartSpline, data: 'metrics', w: 6, h: 4 },
  { type: 'stat', label: t('dashboards.type.stat.label'), desc: t('dashboards.type.stat.desc'), icon: Hash, data: 'metrics', w: 3, h: 2 },
  { type: 'gauge', label: t('dashboards.type.gauge.label'), desc: t('dashboards.type.gauge.desc'), icon: Gauge, data: 'metrics', w: 3, h: 3 },
  { type: 'bargauge', label: t('dashboards.type.bargauge.label'), desc: t('dashboards.type.bargauge.desc'), icon: ChartBarBig, data: 'metrics', w: 4, h: 4 },
  { type: 'table', label: t('dashboards.type.table.label'), desc: t('dashboards.type.table.desc'), icon: Table, data: 'metrics', w: 6, h: 4 },
  { type: 'pie', label: t('dashboards.type.pie.label'), desc: t('dashboards.type.pie.desc'), icon: ChartPie, data: 'metrics', w: 4, h: 4 },
  { type: 'statusgrid', label: t('dashboards.type.statusgrid.label'), desc: t('dashboards.type.statusgrid.desc'), icon: LayoutGrid, data: 'metrics', w: 6, h: 3 },
  { type: 'alerts', label: t('dashboards.type.alerts.label'), desc: t('dashboards.type.alerts.desc'), icon: Bell, data: 'alerts', w: 4, h: 4 },
  { type: 'logs', label: t('dashboards.type.logs.label'), desc: t('dashboards.type.logs.desc'), icon: ScrollText, data: 'logs', w: 6, h: 4 },
  { type: 'text', label: t('dashboards.type.text.label'), desc: t('dashboards.type.text.desc'), icon: Type, data: 'text', w: 4, h: 2 },
]
export const typeInfo = (type) => WIDGET_TYPES.find((x) => x.type === type) ?? WIDGET_TYPES[0]

// ——— Ready metrics ———
// by: which breakdowns make sense; filters: which labels can narrow it down
export const PRESETS = [
  { id: 'host_cpu', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_cpu'), metric: 'host_cpu_usage_percent', by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_mem', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_mem'), metric: 'host_memory_usage_percent', by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_disk', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_disk'), metric: 'host_disk_usage_percent', by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_load', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_load'), expr: (f) => `host_load1${f} / host_cpu_cores${f}`, by: ['host'], filters: ['project', 'host'] },
  { id: 'host_net', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_net'), metric: 'host_network_receive_bytes_total', counter: true, by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_up', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_up'), metric: 'host_up', agg: 'sum', by: ['project'], filters: ['project'] },
  { id: 'ctr_cpu', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_cpu'), metric: 'container_cpu_usage_percent', by: ['container', 'host', 'project'], filters: ['project', 'host'] },
  { id: 'ctr_mem', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_mem'), metric: 'container_memory_rss_bytes', by: ['container', 'host', 'project'], filters: ['project', 'host'] },
  { id: 'ctr_mem_limit', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_mem_limit'), expr: (f) => `container_memory_rss_bytes${f} / container_memory_limit_bytes${f} * 100`, by: ['container'], filters: ['project', 'host'], unit: 'percent' },
  { id: 'ctr_restarts', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_restarts'), expr: (f) => `increase(container_restarts_total${f}[1h])`, by: ['container'], filters: ['project', 'host'] },
  { id: 'ctr_up', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_up'), metric: 'container_up', agg: 'sum', by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'log_errors', group: t('metrics.group.logs'), title: t('dashboards.preset.log_errors'), expr: (f) => `rate(log_lines_total${f.replace('}', ', level="error"}') || '{level="error"}'}[5m])`, by: ['project', 'host', 'source'], filters: ['project', 'host'] },
  { id: 'log_levels', group: t('metrics.group.logs'), title: t('dashboards.preset.log_levels'), expr: (f) => `sum by (level) (rate(log_lines_total${f}[5m]))`, by: [], fixedBy: 'level', filters: ['project', 'host'] },
  { id: 'svc_rps', group: t('metrics.group.otlp'), title: t('dashboards.preset.svc_rps'), metric: 'http_requests_total', counter: true, by: ['service'], filters: ['project'] },
  { id: 'svc_5xx', group: t('metrics.group.otlp'), title: t('dashboards.preset.svc_5xx'), expr: (f, by) => `sum${by} (rate(http_requests_total${f.replace('}', ', code=~"5.."}') || '{code=~"5.."}'}[5m])) / sum${by} (rate(http_requests_total${f}[5m])) * 100`, by: ['service'], filters: ['project'], unit: 'percent', ownBy: true },
  { id: 'svc_p95', group: t('metrics.group.otlp'), title: t('dashboards.preset.svc_p95'), metric: 'http_request_duration_seconds', by: ['service'], filters: ['project'] },
]
export const presetById = (id) => PRESETS.find((p) => p.id === id) ?? PRESETS[0]

// Breakdown: 'series' as is, 'sum' as one number, 'avg'/'max' over all, 'by:<label>' by a label
export const SPLITS = [
  { value: 'series', label: t('dashboards.split.series') },
  { value: 'by', label: t('dashboards.split.by') },
  { value: 'sum', label: t('dashboards.split.sum') },
  { value: 'avg', label: t('dashboards.split.avg') },
  { value: 'max', label: t('dashboards.split.max') },
]

// "by hosts": the whole breakdown caption, the grammatical case depends on the language
const BY_LABELS = ['host', 'project', 'container', 'service', 'source', 'level']
export const byLabel = (l) => (BY_LABELS.includes(l) ? t(`dashboards.by.${l}`) : t('dashboards.by.other', { label: l }))

/** PromQL for a ready metric with filters and grouping */
export function presetExpr(preset) {
  const p = presetById(preset.id)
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

export function presetTitle(preset) {
  const p = presetById(preset.id)
  const parts = [p.title]
  if (preset.split === 'by' && preset.by) parts.push(byLabel(preset.by))
  if (preset.host && preset.host !== 'all') parts.push(preset.host.startsWith('$') ? t('dashboards.preset.selectedHost') : preset.host)
  else if (preset.project && preset.project !== 'all') parts.push(PROJECTS.find((x) => x.id === preset.project)?.name)
  return parts.filter(Boolean).join(' · ')
}

/** Widget queries: a ready metric turns into one PromQL query */
export function widgetQueries(widget) {
  const d = widget.data
  if (d.mode === 'preset') return [{ expr: presetExpr(d.preset), legend: d.preset.legend ?? '' }]
  if (d.mode === 'promql') return d.queries.filter((q) => q.expr.trim())
  return []
}

// ——— Dashboard variables ———
export const VARIABLE_SOURCES = [
  { value: 'host', label: t('dashboards.varSource.host') },
  { value: 'project', label: t('dashboards.varSource.project') },
  { value: 'container', label: t('dashboards.varSource.container') },
  { value: 'service', label: t('dashboards.varSource.service') },
]

export function variableOptions(source) {
  if (source === 'host') return HOSTS.map((h) => h.id)
  if (source === 'project') return PROJECTS.map((p) => p.id)
  if (source === 'container') return [...new Set(allContainers().map((c) => c.name))].sort()
  if (source === 'service') return LOG_SOURCES.filter((s) => s.type === 'service').map((s) => s.name)
  return []
}

/** $host → the variable value; "all" → .* (so queries have =~"$host") */
export function substitute(text, vars) {
  return text.replace(/\$([a-zA-Z_]\w*)/g, (all, name) => {
    if (!(name in vars)) return all
    const v = vars[name]
    return v === 'all' || v == null ? '.*' : v
  })
}

// ——— Values, thresholds, units ———
export const REDUCERS = [
  { value: 'last', label: t('dashboards.reducer.last') },
  { value: 'avg', label: t('dashboards.reducer.avg') },
  { value: 'max', label: t('dashboards.reducer.max') },
  { value: 'min', label: t('dashboards.reducer.min') },
]

export function reduce(values, how = 'last') {
  const xs = values.filter((v) => v != null)
  if (!xs.length) return null
  if (how === 'avg') return xs.reduce((a, b) => a + b, 0) / xs.length
  if (how === 'max') return Math.max(...xs)
  if (how === 'min') return Math.min(...xs)
  return xs.at(-1)
}

export const UNITS = [
  { value: 'auto', label: t('dashboards.unit.auto') },
  { value: 'none', label: t('dashboards.unit.none') },
  { value: 'percent', label: t('dashboards.unit.percent') },
  { value: 'bytes', label: t('dashboards.unit.bytes') },
  { value: 'bytes_rate', label: t('dashboards.unit.bytesRate') },
  { value: 'seconds', label: t('dashboards.unit.seconds') },
  { value: 'per_sec', label: t('dashboards.unit.perSec') },
  { value: 'celsius', label: '°C' },
]

/** Whether thresholds are set (empty fields are not set) */
export const hasThresholds = (thr) => !!thr && [thr.warn, thr.crit].some((v) => v != null && v !== '')

/** ok | warn | crit by the widget thresholds (in display units) */
export function levelOf(value, thr) {
  if (value == null || !thr) return 'ok'
  const above = thr.mode !== 'below'
  const hit = (lim) => lim != null && lim !== '' && (above ? value >= Number(lim) : value <= Number(lim))
  if (hit(thr.crit)) return 'crit'
  if (hit(thr.warn)) return 'warn'
  return 'ok'
}

export const LEVEL_COLOR = { ok: 'var(--status-ok)', warn: 'var(--status-warn)', crit: 'var(--status-crit)' }
export const PALETTE = ['#2f5f9e', '#e0905f', '#5a9a6b', '#8a63c9', '#c9a227', '#3a9fb5', '#d0607a', '#7a8a3a', '#9a8f86', '#4f8fe6']

/**
 * Widget data: series in display units (already divided by the scale),
 * the label format, and an error if the query did not parse.
 */
export function runWidget(widget, t, vars = {}) {
  const queries = widgetQueries(widget)
  if (!queries.length) return { series: [], times: [], format: unitFormat('none', 0), empty: true }
  const store = metricStore(t)
  const raw = []
  let unit = null
  const warnings = new Set()
  for (const [k, q] of queries.entries()) {
    const expr = substitute(q.expr, vars)
    try {
      const ast = parse(expr)
      const res = evaluate(ast, store)
      res.warnings.forEach((w) => warnings.add(w))
      const list = res.kind === 'scalar' ? [{ labels: {}, values: res.values }] : res.series
      const names = legendNames(list, substitute(q.legend ?? '', vars))
      list.forEach((s, j) => raw.push({ id: `${k}:${labelString(s.labels)}`, query: k, name: names[j], labels: s.labels, values: s.values }))
      unit ??= unitOf(ast)
    } catch (e) {
      return { series: [], times: store.times, error: e instanceof PromqlError ? `${String.fromCharCode(65 + k)}: ${e.message}` : e.message }
    }
  }
  const chosen = widget.options?.unit && widget.options.unit !== 'auto' ? widget.options.unit : unit ?? 'none'
  const maxAbs = Math.max(0, ...raw.flatMap((s) => s.values.filter((v) => v != null).map(Math.abs)))
  const format = unitFormat(chosen, maxAbs)
  if (widget.options?.decimals != null && widget.options.decimals !== '') format.decimals = Number(widget.options.decimals)
  const series = raw.map((s, k) => ({
    ...s,
    color: PALETTE[k % PALETTE.length],
    values: s.values.map((v) => (v == null ? null : v / format.scale)),
  }))
  return { series, times: store.times, format, warnings: [...warnings], empty: !series.length }
}

export const fmt = (v, format) => {
  if (v == null || Number.isNaN(v)) return '—'
  const d = format?.decimals ?? 1
  return new Intl.NumberFormat(localeTag(), { minimumFractionDigits: d, maximumFractionDigits: d }).format(v)
}

// ——— Default settings for each kind ———
const THR = () => ({ warn: '', crit: '', mode: 'above' })
export function defaultOptions(type) {
  switch (type) {
    case 'timeseries':
      return { style: 'line', legend: true, unit: 'auto', decimals: '', thresholds: THR(), color: null }
    case 'stat':
      return { reducer: 'last', sparkline: true, unit: 'auto', decimals: '', thresholds: THR(), color: null }
    case 'gauge':
      return { reducer: 'last', min: '', max: '', unit: 'auto', decimals: '', thresholds: { warn: 80, crit: 90, mode: 'above' } }
    case 'bargauge':
      return { reducer: 'last', limit: 10, sort: 'desc', unit: 'auto', decimals: '', thresholds: THR(), color: null }
    case 'table':
      return { reducer: 'last', sparkline: true, limit: 50, unit: 'auto', decimals: '', thresholds: THR() }
    case 'pie':
      return { reducer: 'last', limit: 8, unit: 'auto', decimals: '' }
    case 'statusgrid':
      return { reducer: 'last', unit: 'auto', decimals: '', thresholds: { warn: 80, crit: 90, mode: 'above' } }
    case 'alerts':
      return { state: 'all', project: 'all' }
    case 'logs':
      return { host: '', type: '', levels: ['error', 'warn'], text: '', limit: 50 }
    case 'text':
      return { text: t('dashboards.textDefault') }
    default:
      return {}
  }
}

export function freshWidget(type, id) {
  const info = typeInfo(type)
  return {
    id,
    type,
    title: '',
    description: '',
    w: info.w,
    h: info.h,
    data:
      info.data === 'metrics'
        ? { mode: 'preset', preset: { id: 'host_cpu', project: 'all', host: 'all', split: 'series', by: 'host', legend: '' }, queries: [{ expr: '', legend: '' }] }
        : { mode: info.data },
    options: defaultOptions(type),
  }
}

/** The title, if the user did not set one */
export function autoTitle(widget) {
  if (widget.data.mode === 'preset') return presetTitle(widget.data.preset)
  if (widget.data.mode === 'promql') {
    const e = widget.data.queries.find((q) => q.expr.trim())?.expr ?? ''
    return e.length > 48 ? `${e.slice(0, 46)}…` : e || typeInfo(widget.type).label
  }
  return { alerts: t('dashboards.type.alerts.label'), logs: t('dashboards.type.logs.label'), text: t('dashboards.autoTitle.note') }[widget.type] ?? typeInfo(widget.type).label
}
