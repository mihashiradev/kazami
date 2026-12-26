// Widget kinds, ready metrics and computing widget data.
import {
  Bell,
  ChartBarBig,
  ChartPie,
  ChartSpline,
  Gauge,
  Hash,
  Heading,
  LayoutGrid,
  ScrollText,
  Table,
  Type,
} from 'lucide-vue-next'
import { localeTag, t } from '@/i18n'
import { labelString, legendNames, unitFormat } from '@/lib/promql/format'

// ——— Kinds ———
// data: where the data comes from: metrics (a ready metric, PromQL or a count over logs), alerts, logs, text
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
  { type: 'heading', label: t('dashboards.type.heading.label'), desc: t('dashboards.type.heading.desc'), icon: Heading, data: 'text', w: 12, h: 1 },
]
export const typeInfo = (type) => WIDGET_TYPES.find((x) => x.type === type) ?? WIDGET_TYPES[0]

// ——— Ready metrics ———
// by: which breakdowns make sense; filters: which labels can narrow it down
export const PRESETS = [
  { id: 'host_cpu', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_cpu'), by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_mem', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_mem'), by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_disk', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_disk'), by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_load', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_load'), by: ['host'], filters: ['project', 'host'] },
  { id: 'host_net', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_net'), by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_gpu', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_gpu'), by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'host_up', group: t('metrics.group.hosts'), title: t('dashboards.preset.host_up'), by: ['project'], filters: ['project'] },
  { id: 'proc_cpu', group: t('metrics.group.hosts'), title: t('dashboards.preset.proc_cpu'), by: ['process', 'container', 'host'], filters: ['project', 'host'] },
  { id: 'proc_mem', group: t('metrics.group.hosts'), title: t('dashboards.preset.proc_mem'), by: ['process', 'container', 'host'], filters: ['project', 'host'] },
  { id: 'ctr_cpu', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_cpu'), by: ['container', 'host', 'project'], filters: ['project', 'host'] },
  { id: 'ctr_mem', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_mem'), by: ['container', 'host', 'project'], filters: ['project', 'host'] },
  { id: 'ctr_mem_limit', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_mem_limit'), by: ['container'], filters: ['project', 'host'], unit: 'percent' },
  { id: 'ctr_restarts', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_restarts'), by: ['container'], filters: ['project', 'host'] },
  { id: 'ctr_up', group: t('metrics.group.containers'), title: t('dashboards.preset.ctr_up'), by: ['host', 'project'], filters: ['project', 'host'] },
  { id: 'log_errors', group: t('metrics.group.logs'), title: t('dashboards.preset.log_errors'), by: ['project', 'host', 'source'], filters: ['project', 'host'] },
  { id: 'log_levels', group: t('metrics.group.logs'), title: t('dashboards.preset.log_levels'), by: [], fixedBy: 'level', filters: ['project', 'host'] },
  { id: 'svc_rps', group: t('metrics.group.otlp'), title: t('dashboards.preset.svc_rps'), by: ['service'], filters: ['project'] },
  { id: 'svc_5xx', group: t('metrics.group.otlp'), title: t('dashboards.preset.svc_5xx'), by: ['service'], filters: ['project'], unit: 'percent' },
  { id: 'svc_p95', group: t('metrics.group.otlp'), title: t('dashboards.preset.svc_p95'), by: ['service'], filters: ['project'] },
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
const BY_LABELS = ['host', 'project', 'container', 'service', 'source', 'level', 'process']
export const byLabel = (l) => (BY_LABELS.includes(l) ? t(`dashboards.by.${l}`) : t('dashboards.by.other', { label: l }))

/** projectName(id) is the name of the project */
export function presetTitle(preset, projectName) {
  const p = presetById(preset.id)
  const parts = [p.title]
  if (preset.split === 'by' && preset.by) parts.push(byLabel(preset.by))
  if (preset.host && preset.host !== 'all') parts.push(preset.host.startsWith('$') ? t('dashboards.preset.selectedHost') : preset.host)
  else if (preset.project && preset.project !== 'all') parts.push(projectName(preset.project))
  return parts.filter(Boolean).join(' · ')
}

// ——— Dashboard variables ———
export const VARIABLE_SOURCES = [
  { value: 'host', label: t('dashboards.varSource.host') },
  { value: 'project', label: t('dashboards.varSource.project') },
  { value: 'container', label: t('dashboards.varSource.container') },
  { value: 'service', label: t('dashboards.varSource.service') },
  { value: 'label', label: t('dashboards.varSource.label') },
]

// $host, or ${host} if a letter follows right away
const VARIABLE = /\$(?:([a-zA-Z_]\w*)|\{([a-zA-Z_]\w*)\})/g
export const usesVariable = (text, name) => [...(text ?? '').matchAll(VARIABLE)].some((m) => (m[1] ?? m[2]) === name)
/** The widget title with the selected values */
export const titleWith = (title, vars) => title.replace(VARIABLE, (all, a, b) => (!vars || !((a ?? b) in vars) ? all : vars[a ?? b] === 'all' ? t('dashboards.wiz.allLower') : vars[a ?? b]))

/**
 * For captions and links: $host → the variable value; "all" → .* (so queries have =~"$host").
 * In queries to the hub, the hub substitutes the variables itself.
 */
export function substitute(text, vars) {
  return text.replace(VARIABLE, (all, a, b) => {
    const name = a ?? b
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
  // "Last" only if the series is still alive: otherwise a vanished host would show an old number
  const xs = (how === 'last' ? values.slice(-3) : values).filter((v) => v != null)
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
export const PALETTE = ['var(--series-1)', 'var(--series-2)', 'var(--series-3)', 'var(--chart-violet)', 'var(--chart-gold)', 'var(--chart-teal)', 'var(--chart-rose)', 'var(--chart-olive)', 'var(--series-5)', 'var(--chart-sky)']

// A host or source was moved to another project: the old series ended where the new one began.
// On a dashboard it is one line. The overlap is how long PromQL still remembers the last point.
const LOOKBACK = 5 * 60_000
function joinMoved(series, times) {
  const groups = new Map()
  for (const s of series) {
    const { project, ...rest } = s.labels
    const key = JSON.stringify(Object.entries(rest).sort())
    groups.set(key, [...(groups.get(key) ?? []), s])
  }
  return [...groups.values()].flatMap((list) => {
    if (list.length === 1 || !(list[0].labels.host || list[0].labels.job)) return list
    const at = (i) => (i < 0 ? 0 : new Date(times[i]).getTime())
    const spans = list
      .map((s) => ({ s, from: s.values.findIndex((v) => v != null), to: s.values.findLastIndex((v) => v != null) }))
      .sort((a, b) => a.from - b.from)
    if (spans.some((x, i) => i && at(spans[i - 1].to) - at(x.from) > LOOKBACK)) return list // are alive at the same time
    const last = spans.at(-1).s
    return [{ ...last, values: last.values.map((_, i) => spans.findLast((x) => x.s.values[i] != null)?.s.values[i] ?? null) }]
  })
}

const EMPTY = { series: [], times: [], format: unitFormat('none', 0), empty: true }

/**
 * Widget data from the responses to its queries: series in display units (already divided by the scale)
 * and the label format.
 * @param {any} widget
 * @param {{ times: number[], unit: string, legend: string, series: { labels: Record<string, string>, values: (number | null)[] }[], warnings?: string[] }[]} answers
 */
export function shapeWidget(widget, answers, vars = {}) {
  const raw = answers.flatMap((a, k) => {
    const series = a.names ? a.series : joinMoved(a.series, a.times) // a count already has its captions
    const names = a.names ?? legendNames(series, substitute(a.legend ?? '', vars))
    return series.map((s, j) => ({ id: `${k}:${labelString(s.labels)}`, query: k, name: names[j], labels: s.labels, values: s.values }))
  })
  if (!raw.length) return EMPTY
  const own = widget.options?.unit
  let maxAbs = 0
  for (const s of raw) for (const v of s.values) if (v != null) maxAbs = Math.max(maxAbs, Math.abs(v))
  const format = unitFormat(own && own !== 'auto' ? own : answers[0].unit, maxAbs)
  // Countable things are counted in whole numbers: 12, not 12.0
  const whole = !format.suffix && raw.every((s) => s.values.every((v) => v == null || Number.isInteger(v)))
  format.decimals = answers[0].decimals ?? (whole ? 0 : format.decimals)
  if (widget.options?.decimals != null && widget.options.decimals !== '') format.decimals = Number(widget.options.decimals)
  return {
    series: raw.map((s, k) => ({ ...s, color: PALETTE[k % PALETTE.length], values: s.values.map((v) => (v == null ? null : v / format.scale)) })),
    times: answers[0].times,
    format,
    warnings: [...new Set(answers.flatMap((a) => a.warnings ?? []))],
    empty: false,
  }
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
export function autoTitle(widget, projectName) {
  if (widget.data.mode === 'preset') return presetTitle(widget.data.preset, projectName)
  if (widget.data.mode === 'promql' || widget.data.mode === 'count') {
    const e = widget.data.mode === 'count' ? widget.data.count.query.replace(/^\s*\|\s*/, '') : (widget.data.queries.find((q) => q.expr.trim())?.expr ?? '')
    return e.length > 48 ? `${e.slice(0, 46)}…` : e || typeInfo(widget.type).label
  }
  return { alerts: t('dashboards.type.alerts.label'), logs: t('dashboards.type.logs.label'), text: t('dashboards.autoTitle.note'), heading: t('dashboards.type.heading.label') }[widget.type] ?? typeInfo(widget.type).label
}
