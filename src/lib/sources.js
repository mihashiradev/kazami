import { t } from '@/i18n'
import { num } from '@/lib/format'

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

// The "heavy" metric threshold: above this many series we highlight it and advise a filter
export const HEAVY_SERIES = 5000

/** "1 series", "774 series", "18.4K series" */
export const seriesCount = (n) => t('sources.seriesCount', { n: seriesText(n) }, n >= 1e4 ? 5 : n)

// What a source sends: the data holds the metrics/logs/traces identifiers. Russian words
// are for sources saved in the browser before the translation. Unknown ones are shown as is.
const SIGNAL_KEYS = { метрики: 'metrics', логи: 'logs', трейсы: 'traces', metrics: 'metrics', logs: 'logs', traces: 'traces' }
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
