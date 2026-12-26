// Traces: captions, service colors and the span tree, shared by screens, demo and hub
import { hash } from '@/lib/random'
import { num } from '@/lib/format'
import { t } from '@/i18n'

export const BUCKETS = 60 // columns on the duration map
export const KINDS = ['server', 'client', 'producer', 'consumer', 'internal']
export const kindLabel = (kind) => (KINDS.includes(kind) ? t(`traces.kind.${kind}`) : kind)
export const TRACE_ID = /^[0-9a-f]{32}$/i

const MS = 1e6
const SEC = 1e9
const MIN = 60 * SEC

/** Duration in nanoseconds: "840 µs", "12.4 ms", "1.34 s", "2 min 5 s" */
export function spanText(ns) {
  if (ns == null) return '—'
  if (ns < 999.5e3) return t('traces.unit.us', { n: num(ns / 1e3, ns < 9950 ? 1 : 0) })
  if (ns < 999.5 * MS) return t('traces.unit.ms', { n: num(ns / MS, ns < 9.95 * MS ? 1 : 0) })
  if (ns < 59.95 * SEC) return t('traces.unit.s', { n: num(ns / SEC, ns < 9.995 * SEC ? 2 : 1) })
  const s = Math.round(ns / SEC)
  return s < 3600 ? t('traces.unit.min', { m: Math.floor(s / 60), s: s % 60 }) : t('traces.unit.h', { h: Math.floor(s / 3600), m: Math.floor((s % 3600) / 60) })
}
/** A round axis value: "100 ms", "1 s" */
export function tickText(ns) {
  const short = (n) => num(n, Number.isInteger(n) ? 0 : Number.isInteger(n * 10) ? 1 : 2)
  if (ns >= MIN && ns % MIN === 0) return t('traces.unit.minOnly', { m: short(ns / MIN) })
  if (ns >= SEC) return t('traces.unit.s', { n: short(ns / SEC) })
  return ns >= MS || ns === 0 ? t('traces.unit.ms', { n: short(ns / MS) }) : t('traces.unit.us', { n: short(ns / 1e3) })
}

/** Round scale ticks from from to to, no more than max */
export function timeTicks(from, to, max) {
  const rough = (to - from) / Math.max(1, max)
  const pow = 10 ** Math.floor(Math.log10(Math.max(1, rough)))
  const step = rough >= MIN / 2 ? Math.ceil(rough / MIN) * MIN : [1, 2, 5, 10].map((k) => k * pow).find((s) => s >= rough)
  const out = []
  for (let ns = Math.ceil(from / step) * step; ns <= to; ns += step) out.push(ns)
  return out
}

// No red here: it is only for errors
const PALETTE = ['--series-1', '--series-2', '--series-3', '--chart-violet', '--chart-gold', '--chart-teal', '--chart-rose', '--chart-olive', '--series-4'].map((v) => `var(${v})`)
/** Service colors: one name almost always gets the same one, different names on screen get different ones while the palette lasts */
export function serviceColors(names) {
  const out = new Map()
  const taken = new Set()
  for (const name of [...new Set(names)].sort()) {
    let at = hash(name) % PALETTE.length
    for (let k = 0; k < PALETTE.length && taken.has(at); k++) at = (at + 1) % PALETTE.length
    if (taken.size < PALETTE.length) taken.add(at)
    out.set(name, PALETTE[at])
  }
  return out
}

export const traceLink = (id, span) => ({ path: `/traces/${id}`, query: span ? { span } : {} })

const quote = (s) => (/^[\p{L}\p{N}_./@%+-]+$/u.test(s) ? s : `"${s.replace(/[\\"]/g, '\\$&')}"`)
/** A search condition on a span field */
export const condition = (field, value) => `${quote(field)}:${quote(String(value))}`

/** The log window around an interval: machine clocks differ a little */
const AROUND = 60_000
/** The address of this request's logs; span: only one of its steps */
export const logsOf = (trace, span) => ({
  path: '/logs',
  query: { q: span ? `span_id:=${span.id}` : `trace_id:=${trace.id}`, from: String(Math.floor(trace.start - AROUND)), to: String(Math.ceil(trace.start + trace.took / MS + AROUND)) },
})

/** Spans hidden under collapsed ones. The list is in tree order */
export function openSpans(spans, folded) {
  const out = []
  let under = Infinity
  for (const s of spans) {
    if (s.depth > under) continue
    under = folded.has(s.id) ? s.depth : Infinity
    out.push(s)
  }
  return out
}

/** What to show first: the deepest span with an error is usually the cause; without errors, the start of the trace */
export const mainSpan = (spans) => spans.filter((s) => s.status === 'error').sort((a, b) => b.depth - a.depth)[0] ?? spans[0] ?? null
