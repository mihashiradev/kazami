// Demo data of services: types, usual load, charts and suggested rules.
// Temporary, to show the screens: in the hub this will be computed from metrics
import { noiseAt } from '@/lib/random'
import { lastValue } from '@/lib/format'
import { requestNumbers } from '@/lib/services'
import { TYPES, numbersOf, typeLane } from '@/lib/types'
import { t } from '@/i18n'
import { only } from '@/data/amountMock'

// ——— Who already has metrics connected ———
export const CONNECTED = {
  'prod-db-postgres-db-01': 'postgres-db-01',
  'prod-cache-redis-cache-01': 'redis-cache-01',
  'prod-proxy-nginx': 'nginx-prod',
  'prod-host-wordpress-db': 'mysql-web-02',
}

// ——— Services without Docker containers ———
const otlp = (name, version, count, load) => ({
  id: `prod-shop-${name}`, name, stack: 'shop', project: 'prod', kind: 'app', type: null, origin: 'otlp', source: 'otel-gateway', versions: [version],
  instances: Array.from({ length: count }, (_, i) => ({ name: `${name}-${i + 1}`, version })), load,
})
export const EXTRA_SERVICES = only([
  otlp('checkout', '2.14.3', 3, { rps: 186, p95: 212, err: 0.4, cpu: 38, mem: 1180 }),
  otlp('payments', '4.1.0', 2, { rps: 41, p95: 1340, err: 6.2, cpu: 21, mem: 760, partial: true }),
  otlp('auth', '1.27.1', 2, { rps: 320, p95: 38, err: 0.1, cpu: 12, mem: 410 }),
  { id: 'prod-host-wordpress-db', name: 'wordpress-db', stack: '', project: 'prod', kind: 'data', type: 'mysql', origin: 'program', host: 'web-02', versions: ['8.4'], load: { cpu: 7, mem: 2600 } },
], { partial: ['prod-shop-checkout'], min: [], empty: [] })

// ——— Usual load by type ———
const GB = 1024 ** 3
const LOAD = {
  'prod-db-postgres-db-01': { conn: 142, max: 200, tps: 1840, hit: 99.2, size: 412 * GB, longest: 48, rows: 96_000 },
  'prod-cache-redis-cache-01': { ops: 12400, mem: 9.6 * GB, max: 12 * GB, hit: 97.1, clients: 318, keys: 4.2e6 },
  'prod-proxy-nginx': { rps: 940, active: 612 },
  'prod-host-wordpress-db': { conn: 23, max: 151, qps: 310, hit: 98.4, slow: 0.4 },
}
const DEFAULT = {
  postgres: { conn: 12, max: 100, tps: 34, hit: 98.7, size: 9.4 * GB, longest: 3, rows: 2000 },
  redis: { ops: 420, mem: 0.18 * GB, max: 0.5 * GB, hit: 93, clients: 14, keys: 98_000 },
  nginx: { rps: 58, active: 34 },
  mysql: { conn: 9, max: 151, qps: 44, hit: 97.5, slow: 0.02 },
}

const round = (v, d) => Math.round(v * 10 ** d) / 10 ** d
const plus = (...lists) => lists[0].map((v, i) => (v == null ? null : lists.reduce((n, l) => n + l[i], 0)))

/**
 * Series of a program of a known type in the same units as the exporter: numbers — main numbers, charts — chart series
 * in the order of the description, limits — limits. wave — load of the service's hosts relative to usual, null — the host was silent.
 */
function rowsOf(s, wave) {
  const load = { ...DEFAULT[s.type], ...LOAD[s.id] }
  const line = (base, key, { amp = 1, noise = 0.12, d = 0, max = Infinity } = {}) =>
    wave.map((w, i) => (w == null ? null : round(Math.min(max, Math.max(0, base * (1 + (w - 1) * amp) * (1 + noiseAt(`${s.id}${key}`, i) * noise))), d)))
  const percent = (key, noise) => line(load.hit, key, { amp: 0, noise, d: 1, max: 100 })
  if (s.type === 'postgres') {
    const conn = [line(load.conn * 0.32, 'act', { noise: 0.3 }), line(load.conn * 0.6, 'idle', { amp: 0.3 }), line(load.conn * 0.08, 'wait', { noise: 0.6 })]
    const [commit, rollback] = [line(load.tps, 'tps'), line(load.tps * 0.006, 'rb', { noise: 0.8, d: 1 })]
    const hit = percent('hit', 0.006)
    const size = wave.map((w, i) => (w == null ? null : load.size * (1 - (wave.length - i) * 0.0006)))
    return {
      numbers: { conn: plus(...conn), tps: plus(commit, rollback), hit, size }, limits: { conn: load.max, connections: load.max },
      charts: { connections: conn, transactions: [commit, rollback], cacheHit: [hit], rows: [line(load.rows, 'rr', { noise: 0.3 }), line(load.rows * 0.07, 'rw', { noise: 0.4 })], longest: [line(load.longest, 'long', { noise: 1.4 }), line(load.longest * 0.3, 'intx', { noise: 1.8 })], dbSize: [size] },
    }
  }
  if (s.type === 'mysql') {
    const [conn, qps, hit, slow] = [line(load.conn, 'conn', { noise: 0.25 }), line(load.qps, 'qps'), percent('hit', 0.01), line(load.slow, 'slow', { noise: 1.6, d: 2 })]
    return {
      numbers: { conn, qps, hit, slow }, limits: { conn: load.max, connections: load.max },
      charts: { connections: [conn, line(load.conn * 0.12, 'run', { noise: 0.8 })], queries: [qps, line(load.qps * 0.74, 'r', { noise: 0.2 }), line(load.qps * 0.12, 'w', { noise: 0.4 })], cacheHit: [hit], slowQueries: [slow], traffic: [line(load.qps * 240, 'in', { noise: 0.3 }), line(load.qps * 5200, 'out', { noise: 0.3 })] },
    }
  }
  if (s.type === 'redis') {
    const parts = [0.7, 0.18, 0.12].map((k) => line(load.ops * k, `ops${k}`))
    const [mem, hit] = [line(load.mem, 'mem', { amp: 0.05, noise: 0.03 }), percent('hit', 0.015)]
    return {
      numbers: { mem, ops: plus(...parts), hit, keys: line(load.keys, 'keys', { amp: 0.02, noise: 0.01 }) }, limits: { mem: load.max, memoryUsed: load.max },
      charts: { commands: parts, memoryUsed: [mem], cacheHit: [hit], clients: [line(load.clients, 'cl', { amp: 0.4 }), line(0, 'bl')], evicted: [line(0, 'ev'), line(load.ops * 0.004, 'exp', { noise: 0.6, d: 1 })] },
    }
  }
  const [rps, waiting, writing, reading, accepted] = [line(load.rps, 'rps', { d: 1 }), line(load.active * 0.8, 'wait'), line(load.active * 0.17, 'write', { noise: 0.4 }), line(load.active * 0.03, 'read', { noise: 0.8 }), line(load.rps * 0.11, 'acc', { noise: 0.3, d: 1 })]
  return { numbers: { rps, active: plus(waiting, writing, reading), waiting, accepted }, limits: {}, charts: { requests: [rps], connections: [reading, writing, waiting], newConnections: [accepted, line(0, 'drop')] } }
}

/** Metrics of a program of a known type: main — main numbers (the first two show in the list), charts — ready-made charts */
export function typedMetrics(s, wave) {
  const rows = rowsOf(s, wave)
  const type = TYPES[s.type]
  return {
    main: numbersOf(s.type, type.numbers.map(({ key }) => ({ key, value: lastValue(rows.numbers[key]), max: rows.limits[key] }))),
    charts: type.charts.map((c) => ({ ...typeLane(type, c, { values: rows.charts[c.id], limit: rows.limits[c.id] }), id: `${s.id}-${c.id}` })),
  }
}
/** A program's series for a query from its type description: this is how charts copied to a dashboard work */
export function rowsByExpr(s, wave) {
  const rows = rowsOf(s, wave)
  const { numbers, charts } = TYPES[s.type]
  return [...numbers.map((n) => [n.expr, rows.numbers[n.key]]), ...charts.flatMap((c) => c.series.map((x, i) => [x.expr, rows.charts[c.id][i]]))]
}

/** Requests, errors and response time of a program that sends OTLP */
export function requestMetrics({ id, load }, wave) {
  const line = (base, key, { amp = 1, noise = 0.12, d = 0 } = {}) => wave.map((w, i) => (w == null ? null : round(Math.max(0, base * (1 + (w - 1) * amp) * (1 + noiseAt(`${id}${key}`, i) * noise)), d)))
  const chart = (name, unit, decimals, series, extra) => ({ id: `${id}-${name}`, title: t(`services.m.${name}`), unit, decimals, series, ...extra })
  const rps = line(load.rps, 'rps')
  const err = line(load.err, 'err', { amp: 0.2, noise: 0.7, d: 2 })
  const p95 = line(load.p95, 'p95', { amp: 0.6, noise: 0.35 })
  const share = (k) => rps.map((v, i) => (v == null ? null : round(v * k * (1 + noiseAt(`${id}c${k}`, i) * 0.3), 1)))
  const failed = rps.map((v, i) => (v == null ? null : round((v * err[i]) / 100, 1)))
  return {
    main: requestNumbers({ rps: lastValue(rps), err: lastValue(err) ?? 0, p95: lastValue(p95) ?? 0 }),
    charts: [
      chart('requestsByCode', t('services.unit.perSec'), 1, [{ name: '2xx', values: share(0.92) }, { name: '3xx', values: share(0.05) }, { name: '4xx', values: share(0.025) }, { name: '5xx', values: failed }], { of: 'rps', kind: 'bars', stacked: true, compare: true, colors: ['var(--series-1)', 'var(--series-4)', 'var(--status-warn)', 'var(--status-crit)'] }),
      chart('errors', '%', 1, [{ name: '5xx', values: err }], { of: 'err' }),
      chart('latency', t('services.unit.ms'), 0, [{ name: 'p95', values: p95 }, { name: 'p50', values: line(load.p95 * 0.3, 'p50', { amp: 0.5, noise: 0.25 }) }], { of: 'p95', compare: true }),
    ],
  }
}

/** Rules that the demo already has turned on in the prod project */
export const RULES_ON = ['postgres/down', 'postgres/connections', 'postgres/longQuery', 'mysql/down', 'mysql/connections', 'redis/down', 'redis/memory', 'redis/evicted', 'nginx/down', 'nginx/dropped']
