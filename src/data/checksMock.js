// Uptime checks for the demo: in the same shape the hub returns them, and the series of their metrics
import { AMOUNT, byAmount } from '@/data/amountMock'
import { hostById } from '@/data/fleetMock'
import { hash, noiseAt } from '@/lib/random'
import { t } from '@/i18n'

const MIN = 60_000
const DAY = 86_400_000
const loaded = Date.now()
const iso = (at) => new Date(at).toISOString()
const localDay = (at) => new Date(at).toLocaleDateString('en-CA')
export const TODAY = localDay(loaded)

/** What is known about a check: failures — [days ago, minutes, code, detail] */
const seed = (id, kind, target, project, ms, extra = {}) => ({ id, kind, target, project, ms, host: '', options: {}, intervalS: 30, ageDays: 90, broken: [], state: 'up', ...extra })
const SEEDS = [
  seed('shop', 'http', 'https://shop.example.com', 'prod', 184, { cert: [90, 61], options: { method: 'GET', text: 'cart' }, broken: [[4.2, 11, 'http', '502'], [23.6, 38, 'timeout', ''], [57.1, 6, 'http', '503']] }),
  seed('api', 'http', 'https://api.example.com/health', 'prod', 62, { cert: [90, 61], intervalS: 15, options: { method: 'GET', status: '200' }, broken: [[4.2, 9, 'http', '502'], [40.3, 4, 'refused', '']] }),
  seed('mail', 'tcp', 'mail.example.com:993', 'prod', 41, { cert: [90, 9], options: { tls: true }, broken: [[12.4, 23, 'timeout', '']] }),
  seed('dns', 'dns', 'shop.example.com', 'prod', 14, { intervalS: 180, options: { record: 'A', expect: '203.0.113.20' } }),
  seed('admin', 'http', 'http://10.0.1.21:8080/login', 'prod', 27, { host: 'api-01', options: { method: 'GET' }, broken: [[18.7, 17, 'http', '500']] }),
  seed('db', 'tcp', '10.0.1.31:5432', 'prod', 1.4, { host: 'web-01' }),
  seed('billing', 'http', 'https://billing.stage.example.com', 'stage', 210, { host: 'stg-app-01', cert: [90, 44], state: 'down', code: 'http', detail: '503', sinceMin: 24, broken: [[1.3, 46, 'http', '503'], [9.8, 95, 'http', '503'], [31.2, 210, 'timeout', '']] }),
  seed('cdn', 'http', 'https://fra.cdn.example.com/ping', 'edge', 23, { cert: [90, 72], options: { method: 'HEAD' }, broken: [[33.5, 8, 'timeout', '']] }),
  seed('office', 'ping', '192.168.1.1', 'edge', 3.2, { host: 'rpi-gw', state: 'unknown', sinceMin: 14 }),
  seed('landing', 'http', 'https://old.example.com', 'prod', 140, { cert: [90, 27], state: 'paused', broken: [[47.9, 32, 'dns', '']] }),
]
const IDS = byAmount(SEEDS.map((s) => s.id), { partial: ['shop', 'mail', 'billing'], min: ['shop'], empty: [] })
const CITIES = ['fra', 'ams', 'waw', 'sg', 'nyc', 'lon', 'tky', 'sto', 'mad', 'par']
const MANY = AMOUNT !== 'many' ? [] : Array.from({ length: 54 }, (_, i) => {
  const city = CITIES[i % 10]
  const n = Math.floor(i / 10) + 1
  const bad = i % 11 === 3
  return seed(`many-${i}`, i % 4 === 2 ? 'tcp' : 'http', i % 4 === 2 ? `${city}-${n}.example.com:443` : `https://${city}-${n}.example.com`, ['prod', 'stage', 'edge'][i % 3], 20 + (hash(`m${i}`) % 300), {
    named: `${city}-${n}.example.com`, ageDays: 20 + (i % 5) * 15, ...(i % 4 === 2 ? {} : { cert: [90, 8 + ((i * 7) % 70)] }),
    ...(bad ? { state: 'down', code: i % 2 ? 'timeout' : 'http', detail: i % 2 ? '' : '502', sinceMin: 5 + i } : {}), broken: i % 3 ? [] : [[2 + (i % 15), 12, 'timeout', '']],
  })
})

/** How many minutes of downtime fell on each day */
function downByDay(broken, since) {
  const out = {}
  const add = (from, to) => {
    for (let at = from; at < to; at += MIN) out[localDay(at)] = (out[localDay(at)] ?? 0) + 1
  }
  for (const [ago, minutes] of broken) add(loaded - ago * DAY, loaded - ago * DAY + minutes * MIN)
  if (since) add(since, loaded)
  return out
}

function build(s) {
  const since = s.sinceMin != null ? loaded - s.sinceMin * MIN : loaded - (s.broken[0]?.[0] ?? s.ageDays) * DAY
  const down = downByDay(s.broken, s.state === 'down' ? since : null)
  const perMin = 60 / s.intervalS
  const gone = s.state === 'paused' ? 6 : 0 // paused for this many days
  const days = Array.from({ length: s.ageDays - gone }, (_, i) => {
    const at = loaded - (s.ageDays - 1 - i) * DAY
    const day = localDay(at)
    const minutes = day === TODAY ? Math.max(1, (loaded - new Date(loaded).setHours(0, 0, 0, 0)) / MIN) : 1440
    const total = Math.round(minutes * perMin)
    return { day, total, good: Math.max(0, total - Math.round((down[day] ?? 0) * perMin)), ms: Math.round(s.ms * (1 + noiseAt(s.id, i) * 0.3)) }
  })
  return {
    id: s.id, project: s.project, name: s.named ?? t(`checks.demo.${s.id}`), kind: s.kind, target: s.target, options: { timeoutS: 10, ...s.options }, intervalS: s.intervalS, host: s.host,
    state: s.state, problem: s.state === 'unknown' ? 'host_silent' : '', since: iso(since), lastAt: iso(s.state === 'unknown' ? since : loaded - gone * DAY - 9000),
    ms: s.ms, code: s.code ?? '', detail: s.detail ?? '', status: s.kind === 'http' ? Number(s.detail) || 200 : 0,
    cert: s.cert ? { from: iso(loaded - (s.cert[0] - s.cert[1]) * DAY), to: iso(loaded + s.cert[1] * DAY + DAY / 2) } : null,
    days,
    incidents: [
      ...(s.state === 'down' ? [{ startedAt: iso(since), endedAt: null, code: s.code, detail: s.detail }] : []),
      ...s.broken.map(([ago, minutes, code, detail]) => ({ startedAt: iso(loaded - ago * DAY), endedAt: iso(loaded - ago * DAY + minutes * MIN), code, detail })),
    ],
    createdAt: iso(loaded - s.ageDays * DAY), version: 1,
  }
}
export const CHECKS = [...SEEDS.filter((s) => IDS.includes(s.id)), ...MANY].filter((s) => !s.host || hostById(s.host)).map(build)

export const STATUS_PAGES = byAmount(
  [
    { id: 'shop', slug: 'shop', title: t('checks.demo.page.shop'), text: t('checks.demo.page.shopText'), enabled: true, checks: ['shop', 'api', 'mail'] },
    { id: 'team', slug: 'team', title: t('checks.demo.page.team'), text: '', enabled: false, checks: ['admin', 'db', 'billing', 'cdn'] },
  ],
  { partial: [{ id: 'shop', slug: 'shop', title: t('checks.demo.page.shop'), text: '', enabled: true, checks: ['shop'] }], min: [], empty: [] },
).map((p) => ({ ...p, version: 1, createdAt: iso(loaded - 40 * DAY), checks: p.checks.map((id) => ({ id, name: t(`checks.demo.${id}`) })) }))

// ——— Series ———
const SHARE = { resolve: 0.05, connect: 0.12, tls: 0.2, processing: 0.53, transfer: 0.1 }
/** Whether the address responded at this moment: 1, 0 or null — it was not asked */
export function upAt(c, at) {
  if (at < Date.parse(c.createdAt)) return null
  if (c.state === 'new' || (c.state === 'unknown' && at > Date.parse(c.lastAt)) || (c.state === 'paused' && at > (c.pausedAt ?? loaded - 6 * DAY))) return null
  return c.incidents.some((i) => at >= Date.parse(i.startedAt) && (!i.endedAt || at < Date.parse(i.endedAt))) ? 0 : 1
}
/** Response time in ms by time points; empty where there was no response */
export const tookAt = (c, times, key = '') =>
  times.map((at, i) => (upAt(c, at) ? c.ms * (1 + 0.14 * Math.sin(at / 5_400_000 + hash(c.id)) + noiseAt(`${c.id}${key}`, i) * 0.26 + (noiseAt(`${c.id}${key}s`, i) > 0.485 ? 1.4 : 0)) : null))
export function phasesAt(c, took) {
  if (c.kind !== 'http') return {}
  const names = Object.keys(SHARE).filter((p) => p !== 'tls' || c.target.startsWith('https'))
  const parts = took.map((v, i) => {
    const raw = names.map((p) => SHARE[p] * (1 + noiseAt(`${c.id}${p}`, i) * 0.3))
    const whole = raw.reduce((n, x) => n + x, 0)
    return raw.map((x) => (v == null ? null : (v * x) / whole))
  })
  return Object.fromEntries(names.map((p, k) => [p, parts.map((x) => x[k])]))
}
