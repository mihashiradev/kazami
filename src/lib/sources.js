import { t } from '@/i18n'
import { num } from '@/lib/format'

// Connection kinds. push: the source sends on its own, pull: the hub fetches on its own.
export const KINDS = {
  otlp: { label: 'OTLP', short: 'OTLP', mode: 'push', hint: t('sources.kinds.otlp') },
  scrape: { label: 'Prometheus scrape', short: 'Scrape', mode: 'pull', hint: t('sources.kinds.scrape') },
  remote_write: { label: 'Prometheus remote_write', short: 'remote_write', mode: 'push', hint: t('sources.kinds.remoteWrite') },
  syslog: { label: 'Syslog', short: 'Syslog', mode: 'push', hint: t('sources.kinds.syslog') },
}

// Metric types, as Prometheus writes them
export const METRIC_TYPES = {
  counter: t('sources.metricTypes.counter'),
  gauge: t('sources.metricTypes.gauge'),
  histogram: t('sources.metricTypes.histogram'),
  summary: t('sources.metricTypes.summary'),
  unknown: t('sources.metricTypes.unknown'),
}

// Source states: status dot, caption and what to do about it
export const SOURCE_STATUS = {
  ok: { dot: 'ok', label: t('sources.status.ok'), tone: 'ok' },
  unknown: { dot: 'warn', label: t('sources.status.unknown'), tone: 'warn' },
  stale: { dot: 'crit', label: t('sources.status.stale'), tone: 'crit' },
  error: { dot: 'crit', label: t('sources.status.error'), tone: 'crit' },
  paused: { dot: 'off', label: t('sources.status.paused'), tone: 'muted' },
  revoked: { dot: 'off', label: t('sources.status.revoked'), tone: 'muted' },
}

/** Rate: 12 / 840 / 1.2K / 3.4M, without a unit */
export function rate(n) {
  if (n == null) return '—'
  if (n >= 1e6) return t('sources.units.mln', { n: num(n / 1e6, 1) })
  if (n >= 1e4) return t('sources.units.k', { n: num(n / 1e3, 0) })
  if (n >= 1e3) return t('sources.units.k', { n: num(n / 1e3, 1) })
  if (n >= 10 || n === 0) return num(n, 0)
  return num(n, 1)
}

/** Series: 18 400 → "18.4K" */
export const seriesText = (n) => (n >= 1e4 ? t('sources.units.k', { n: num(n / 1e3, 1) }) : num(n, 0))

/** Last data: "now", "3 min ago", "no data for 26 min" */
export function lastSeen(s) {
  if (s.status === 'paused') return t('sources.seen.paused')
  if (s.status === 'revoked') return t('sources.seen.revoked')
  if (s.lastMin < 1) return t('sources.seen.now')
  if (s.status === 'stale') return s.lastMin < 60 ? t('sources.seen.silentMin', { n: s.lastMin }) : t('sources.seen.silentH', { n: Math.round(s.lastMin / 60) })
  return t('sources.seen.minAgo', { n: s.lastMin })
}

/** Why the last scrape failed. The agent sends codes, the hub sends text if it scrapes itself */
export function scrapeError(x) {
  if (!x?.lastCode) return x?.lastError ?? ''
  const at = new URL((x.url || 'http://-').replace(/^\w+:/, 'http:')) // a database address is read as a regular one
  const params = { detail: x.lastError || '—', addr: at.host, name: at.hostname, port: at.port || 80, user: x.username || '—', file: x.secretFile || '—' }
  const code = { format: x.type && 'notStatus', exporter: { missing: 'exporterMissing', kernel: 'exporterKernel' }[x.lastError] }[x.lastCode] || x.lastCode
  return t(`sources.scrapeCode.${code}`, params)
}

// The "heavy" metric threshold: above this many series we highlight it and advise a filter
export const HEAVY_SERIES = 5000

/** "1 series", "774 series", "18.4K series" */
export const seriesCount = (n) => t('sources.seriesCount', { n: seriesText(n) }, n >= 1e4 ? 5 : n)

// What a source sends: the data holds the metrics/logs/traces identifiers. Russian words
// are for sources saved in the browser before the translation. Unknown ones are shown as is.
const SIGNAL_KEYS = { метрики: 'metrics', логи: 'logs', metrics: 'metrics', logs: 'logs', traces: 'traces' }
export const signalLabel = (v) => (SIGNAL_KEYS[v] ? t(`sources.signal.${SIGNAL_KEYS[v]}`) : v)

/**
 * A phrase with code inserts: richText('sources.x', { header: 'Authorization: Bearer' })
 * → [{ text: 'The key is passed in the header ' }, { code: 'Authorization: Bearer' }, { text: '.' }].
 * The dictionary sets the word order, the code is rendered in <code>.
 */
export function richText(key, codes = {}, params = {}, count = null) {
  const marks = Object.fromEntries(Object.keys(codes).map((k) => [k, `\u0001${k}\u0001`]))
  const text = count == null ? t(key, { ...params, ...marks }) : t(key, { ...params, ...marks }, count)
  return text
    .split('\u0001')
    .map((part, i) => (i % 2 ? { code: codes[part] } : { text: part }))
}

// Source series filters
// drop_metric: do not accept metrics whose name matches the pattern (* is any characters)
// drop_label: remove a label from all metrics (series with different values are merged)
export const RULE_TYPES = [
  { value: 'drop_metric', label: t('sources.ruleTypes.dropMetric') },
  { value: 'drop_label', label: t('sources.ruleTypes.dropLabel') },
]
const glob = (pattern) => new RegExp(`^${pattern.trim().replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*')}$`)
export function ruleMatches(rule, family) {
  if (!rule.pattern?.trim()) return false
  if (rule.type === 'drop_metric') {
    try {
      return glob(rule.pattern).test(family.name)
    } catch {
      return false
    }
  }
  return family.labels.includes(rule.pattern.trim())
}
/** How many series a metric will keep after the filters */
export function effectiveSeries(family, rules) {
  let n = family.series
  for (const r of rules ?? []) {
    if (r.enabled === false || !ruleMatches(r, family)) continue
    if (r.type === 'drop_metric') return 0
    n = Math.ceil(n / (family.heavy?.[r.pattern.trim()] ?? 1))
  }
  return n
}
