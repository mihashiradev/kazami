// Units and labels for a query result.
// The unit is derived from the metric name by Prometheus conventions
// (_percent, _bytes, _seconds, _total) and what was done to it (rate, increase).
// If the query recomputed the values itself (for example, / 1024 or * 100), we do not
// guess the unit and show the numbers as they are.
import { t } from '@/i18n'
import { num } from '@/lib/format'

function fromName(name = '') {
  if (name.endsWith('_percent')) return 'percent'
  if (name.endsWith('_bytes_total')) return 'bytes_counter'
  if (name.endsWith('_bytes')) return 'bytes'
  if (name.endsWith('_bytes_per_second')) return 'bytes_rate'
  if (name.endsWith('_seconds')) return 'seconds'
  if (name.endsWith('_celsius')) return 'celsius'
  if (name.endsWith('_total')) return 'counter'
  return 'none'
}

export function unitOf(node) {
  switch (node.type) {
    case 'sel':
      return fromName(node.name)
    case 'paren':
    case 'neg':
      return unitOf(node.expr)
    case 'num':
      return 'none'
    case 'call': {
      const inner = node.args[0] ? unitOf(node.args[0]) : 'none'
      if (['rate', 'irate'].includes(node.fn)) return inner === 'bytes_counter' ? 'bytes_rate' : inner === 'counter' ? 'per_sec' : 'none'
      if (['increase', 'delta'].includes(node.fn)) return inner === 'bytes_counter' ? 'bytes' : 'none'
      if (node.fn === 'count_over_time') return 'none'
      return inner === 'counter' || inner === 'bytes_counter' ? 'none' : inner
    }
    case 'agg':
      return node.op === 'count' ? 'none' : unitOf(node.expr)
    case 'bin': {
      const l = unitOf(node.lhs)
      const r = unitOf(node.rhs)
      if (['==', '!=', '>', '<', '>=', '<='].includes(node.op)) return node.lhs.type === 'num' ? r : l
      if (node.op === '+' || node.op === '-') return node.lhs.type === 'num' ? r : l
      return 'none'
    }
    default:
      return 'none'
  }
}

const BYTES = ['b', 'kib', 'mib', 'gib', 'tib'].map((k) => t(`promql.unit.${k}`))

/** Scale and unit label for the magnitude of the values */
export function unitFormat(unit, maxAbs) {
  if (unit === 'percent') return { scale: 1, suffix: '%', decimals: 1 }
  if (unit === 'celsius') return { scale: 1, suffix: '°C', decimals: 0 }
  if (unit === 'bytes' || unit === 'bytes_rate') {
    let k = 0
    while (k < BYTES.length - 1 && maxAbs / 1024 ** k >= 1024) k++
    return { scale: 1024 ** k, suffix: BYTES[k] + (unit === 'bytes_rate' ? t('promql.unit.perSec') : ''), decimals: maxAbs / 1024 ** k < 10 ? 2 : 1 }
  }
  if (unit === 'seconds') return maxAbs < 1 ? { scale: 0.001, suffix: t('promql.unit.ms'), decimals: 0 } : { scale: 1, suffix: t('promql.unit.s'), decimals: 2 }
  const decimals = maxAbs >= 100 ? 0 : maxAbs >= 10 ? 1 : maxAbs >= 1 ? 2 : 3
  return { scale: 1, suffix: unit === 'per_sec' ? t('promql.unit.perSec') : '', decimals }
}

export const formatValue = (v, f) => (v == null ? '—' : `${num(v / f.scale, f.decimals)}${f.suffix ? ` ${f.suffix}` : ''}`)

/** A metric selector: the name and, if needed, a label condition */
export function selector(name, label, value) {
  const plain = /^[a-zA-Z_:][\w:]*$/.test(name)
  const inside = [...(plain ? [] : [JSON.stringify(name)]), ...(label ? [`${/^[a-zA-Z_]\w*$/.test(label) ? label : JSON.stringify(label)}=${JSON.stringify(value)}`] : [])]
  return `${plain ? name : ''}${inside.length ? `{${inside.join(', ')}}` : ''}`
}

/** {host="web-01", container="nginx"}, as in Prometheus */
export function labelString(labels) {
  const name = labels.__name__ ?? ''
  const rest = Object.entries(labels)
    .filter(([k]) => k !== '__name__')
    .map(([k, v]) => `${k}="${v}"`)
    .join(', ')
  return `${name}{${rest}}`
}

/**
 * Short series labels: only the labels that differ between series.
 * template is a label like "{{host}} · {{container}}", as in Grafana.
 */
export function legendNames(series, template = '') {
  if (template.trim()) {
    return series.map((s) => template.replace(/\{\{\s*([\w:]+)\s*\}\}/g, (_, k) => s.labels[k] ?? ''))
  }
  const keys = new Set(series.flatMap((s) => Object.keys(s.labels)))
  const varying = [...keys].filter((k) => new Set(series.map((s) => s.labels[k])).size > 1)
  const order = ['__name__', 'host', 'container', 'service', 'source', 'mount', 'level', 'code', 'device', 'project', 'type', 'compose', 'image', 'os', 'arch']
  varying.sort((a, b) => (order.indexOf(a) + 1 || 99) - (order.indexOf(b) + 1 || 99))
  // Take labels by importance until the captions become distinct:
  // for CPU by host the host name is enough, without OS and architecture
  const picked = []
  for (const k of varying) {
    picked.push(k)
    const names = series.map((s) => picked.map((p) => s.labels[p] ?? '').join('|'))
    if (new Set(names).size === series.length) break
  }
  return series.map((s) => {
    const parts = picked.map((k) => s.labels[k]).filter(Boolean)
    if (parts.length) return parts.join(' · ')
    const all = Object.entries(s.labels).filter(([k]) => k !== '__name__')
    return all.length ? all.map(([, v]) => v).join(' · ') : s.labels.__name__ ?? t('promql.value')
  })
}
