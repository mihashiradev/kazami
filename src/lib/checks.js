// Uptime checks: kinds, states, reasons in words, days and the form. The same for the hub and the demo.
import { Cable, Globe, Radio, Signpost } from 'lucide-vue-next'
import { num } from '@/lib/format'
import { localeTag, t } from '@/i18n'

export const KINDS = {
  http: { label: t('checks.kind.http'), icon: Globe, placeholder: 'https://shop.example.com' },
  tcp: { label: t('checks.kind.tcp'), icon: Cable, placeholder: 'mail.example.com:993' },
  ping: { label: t('checks.kind.ping'), icon: Radio, placeholder: '10.0.0.1' },
  dns: { label: t('checks.kind.dns'), icon: Signpost, placeholder: 'shop.example.com' },
}
export const RECORDS = ['A', 'AAAA', 'CNAME', 'MX', 'NS', 'TXT']
export const INTERVALS = [15, 30, 60, 180]
export const everyText = (s) => (s % 60 ? t('checks.sec', { n: s }) : t('format.min', { n: s / 60 }))

const STATE = {
  up: { label: t('checks.state.up'), tone: 'ok', dot: 'ok' },
  down: { label: t('checks.state.down'), tone: 'crit', dot: 'crit' },
  unknown: { label: t('checks.state.unknown'), tone: 'warn', dot: 'off' },
  new: { label: t('checks.state.new'), tone: 'muted', dot: 'off' },
  paused: { label: t('checks.state.paused'), tone: 'muted', dot: 'off' },
}
const RANK = { down: 0, unknown: 1, new: 2, up: 3, paused: 4 }
export const isProblem = (c) => c.stateKey === 'down' || c.stateKey === 'unknown'

const PLAIN = ['dns', 'refused', 'timeout', 'tls', 'redirects', 'forbidden', 'no_ping']
const WITH_DETAIL = { cert: ['expired', 'name', 'unknown'], text: ['missing', 'found'], record: ['missing', 'other'] }
/** Why the check failed */
export function reasonText({ code, detail }) {
  if (!code) return ''
  if (code === 'http') return t('checks.reason.http', { n: detail })
  if (PLAIN.includes(code)) return t(`checks.reason.${code}`)
  return WITH_DETAIL[code]?.includes(detail) ? t(`checks.reason.${code}.${detail}`) : t('checks.reason.failed')
}

// ——— Days ———
const DAY = 86_400_000
/** Today by the organization's clock: 2026-12-26 */
export const todayIn = (timeZone) => new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(Date.now())
const dayText = (day) => new Date(`${day}T12:00:00Z`).toLocaleDateString(localeTag(), { day: 'numeric', month: 'long', timeZone: 'UTC' })

/** Availability in percent; null — there were no results */
export function uptimeOf(days, n, today) {
  const from = n && new Date(Date.parse(today) - (n - 1) * DAY).toISOString().slice(0, 10)
  let good = 0
  let total = 0
  for (const d of days) if (!n || d.day >= from) (good += d.good), (total += d.total)
  return total ? (good / total) * 100 : null
}
/** Round down, not to the nearest: 100 % means not a single failure */
export const percent = (v) => (v == null ? '—' : `${num(Math.floor(v * 100) / 100, v === 100 || !v ? 0 : 2)} %`)
const toneOf = (v) => (v == null ? 'off' : v >= 99.9 ? 'ok' : v >= 95 ? 'warn' : 'crit')

/** Daily bars, today is the last one. uptime(d) — the day's availability in percent */
export function dayCells(days, n, today, uptime = (d) => (d.total ? (d.good / d.total) * 100 : null)) {
  const by = new Map(days.map((d) => [d.day, d]))
  return Array.from({ length: n }, (_, i) => {
    const day = new Date(Date.parse(today) - (n - 1 - i) * DAY).toISOString().slice(0, 10)
    const v = by.has(day) ? uptime(by.get(day)) : null
    return { day, tone: toneOf(v), title: `${dayText(day)} · ${v == null ? t('checks.noData') : percent(v)}` }
  })
}

// ——— Certificate ———
export const CERT_SOON = 14
/** How many days the certificate has left: { days, tone }; null — there is none */
export function certOf(cert) {
  if (!cert) return null
  const days = Math.floor((Date.parse(cert.to) - Date.now()) / DAY)
  // Certificates issued for a week or two always expire "soon": also count the share of the term, as in the ready-made rule
  const left = (Date.parse(cert.to) - Date.now()) / (Date.parse(cert.to) - Date.parse(cert.from))
  return { days, to: Date.parse(cert.to), tone: days < 0 ? 'crit' : days < CERT_SOON && left < 0.25 ? 'warn' : 'ok' }
}
export const certText = (c) => (c.days < 0 ? t('checks.certOver') : t('checks.daysLeft', c.days))

// ——— List row ———
const ms = (at) => (at ? Date.parse(at) : null)
/**
 * A check from the hub's response in the form the screens show it.
 * @param {any} c
 * @param {(id: string | null) => any} projectOf
 * @param {string} today
 */
export function rowOf(c, projectOf, today) {
  return {
    ...c, project: projectOf(c.project), stateKey: c.state, ...STATE[c.state], since: ms(c.since), lastAt: ms(c.lastAt),
    reason: c.problem ? t(`checks.problem.${c.problem}`, { host: c.host }) : c.state === 'down' ? reasonText(c) : '',
    ms: c.state === 'up' ? c.ms : null, cert: certOf(c.cert), uptime: uptimeOf(c.days, 30, today), today,
    incidents: c.incidents.map((i) => ({ ...i, at: Date.parse(i.startedAt), till: ms(i.endedAt) })),
  }
}
export const sortChecks = (rows) => [...rows].sort((a, b) => RANK[a.stateKey] - RANK[b.stateKey] || a.name.localeCompare(b.name))
export const msText = (v) => (v == null ? '—' : t('checks.ms', { n: num(v, v < 10 ? 1 : 0) }))

// ——— Form ———
export const emptyForm = (project = null) => ({
  kind: 'http', target: '', name: '', project, host: '', intervalS: 30, timeoutS: 10,
  method: 'GET', status: '', text: '', noText: false, insecure: false, tls: false, record: 'A', expect: '', server: '',
})
export const formOf = (c) => ({
  ...emptyForm(c.project.id), kind: c.kind, target: c.target, name: c.name, host: c.host, intervalS: c.intervalS,
  ...Object.fromEntries(Object.entries(c.options).filter(([, v]) => v !== '' && v != null)),
})
const OPTIONS = { http: ['method', 'status', 'text', 'noText', 'insecure'], tcp: ['tls', 'insecure'], ping: [], dns: ['record', 'expect', 'server'] }
/** The name the form will suggest: the address without extras */
export const nameOf = (target) => target.trim().replace(/^https?:\/\//, '').replace(/[/?#].*$/, '').replace(/^www\./, '')
export const bodyOf = (f, more = {}) => ({
  project: f.project, name: f.name.trim() || nameOf(f.target), kind: f.kind, target: f.target.trim(), intervalS: f.intervalS, host: f.host,
  options: { timeoutS: f.timeoutS, ...Object.fromEntries(OPTIONS[f.kind].map((k) => [k, typeof f[k] === 'string' ? f[k].trim() : f[k]])) }, ...more,
})
/** What is checked, in words: for the parameters card */
export function expectText(c) {
  const o = c.options
  if (c.kind === 'http') return [t('checks.expect.status', { codes: o.status || '200–399' }), o.text && t(o.noText ? 'checks.expect.noText' : 'checks.expect.text', { text: o.text })].filter(Boolean).join(', ')
  if (c.kind === 'tcp') return t(o.tls ? 'checks.expect.tls' : 'checks.expect.tcp')
  if (c.kind === 'ping') return t('checks.expect.ping')
  return o.expect ? t('checks.expect.record', { type: o.record || 'A', value: o.expect }) : t('checks.expect.anyRecord', { type: o.record || 'A' })
}

// ——— Charts ———
const PHASES = ['resolve', 'connect', 'tls', 'processing', 'transfer']
const small = (values) => (Math.max(...values.map((v) => v ?? 0)) < 10 ? 1 : 0)
const alive = (lane) => lane.series.some((s) => s.values.some((v) => v != null))
/** Page lanes: response time and what it is made of. phases — { phase: ms } */
export const checkLanes = ({ took, before, phases }) =>
  [
    { id: 'took', title: t('checks.page.took'), unit: t('checks.unitMs'), decimals: small(took), prev: before, series: [{ name: t('checks.page.took'), values: took }] },
    { id: 'phases', title: t('checks.page.phases'), unit: t('checks.unitMs'), decimals: small(took), stacked: true, series: PHASES.filter((p) => phases[p]).map((p) => ({ name: t(`checks.phase.${p}`), values: phases[p] })) },
  ].filter(alive)
/** Availability bar by the share of successful checks in each point: 1 — responded, 0 — no, null — not checked */
export function upParts(values) {
  const parts = []
  const seen = values.findLastIndex((v) => v != null)
  values.forEach((v, i) => {
    // A couple of empty points at the end — the response has not arrived yet
    const now = v == null && i > seen && values.length - 1 - seen <= 2 ? values[seen] : v
    const tone = now == null ? 'off' : now >= 0.999 ? 'ok' : now <= 0.001 ? 'crit' : 'warn'
    const last = parts.at(-1)
    if (last?.tone === tone) last.to = (i + 1) / values.length
    else parts.push({ from: i / values.length, to: (i + 1) / values.length, tone })
  })
  return parts
}
