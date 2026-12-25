// Demo data of services: types, usual load, charts and suggested rules.
// Temporary, to show the screens: in the hub this will be computed from metrics
import { noiseAt } from '@/lib/random'
import { bytesMb, lastValue, num } from '@/lib/format'
import { rate } from '@/lib/sources'
import { t } from '@/i18n'
import { only } from '@/data/amountMock'

// ——— What program it is ———
const BY_IMAGE = [
  ['postgres', /(^|\/)(postgres|postgis|timescaledb)$/],
  ['mysql', /(^|\/)(mysql|mariadb|percona)$/],
  ['redis', /(^|\/)(redis|valkey)$/],
  ['nginx', /(^|\/)(nginx|openresty)$/],
]
const KIND_OF_TYPE = { postgres: 'data', mysql: 'data', redis: 'data', nginx: 'web' }
const KIND_OF_STACK = { db: 'data', cache: 'data', edge: 'web', monitoring: 'aux', logging: 'aux', ops: 'aux', security: 'aux', mesh: 'aux' }

export function classify(name, stack, repo) {
  if (name === 'redis-sentinel') return { type: null, kind: 'aux' }
  const type = BY_IMAGE.find(([, re]) => re.test(repo))?.[0] ?? null
  return { type, kind: KIND_OF_TYPE[type] ?? KIND_OF_STACK[stack] ?? 'app' }
}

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
const LOAD = {
  'prod-db-postgres-db-01': { conn: 142, max: 200, tps: 1840, hit: 99.2, size: 412, slow: 2, rows: 96 },
  'prod-cache-redis-cache-01': { ops: 12400, mem: 9800, max: 12288, hit: 97.1, clients: 318, evicted: 0, keys: 4.2 },
  'prod-proxy-nginx': { rps: 940, active: 612, err: 0.3, p50: 24, p95: 180, out: 210 },
  'prod-host-wordpress-db': { conn: 23, max: 151, qps: 310, hit: 98.4, slow: 0.4 },
}
const DEFAULT = {
  postgres: { conn: 12, max: 100, tps: 34, hit: 98.7, size: 9.4, slow: 0, rows: 2 },
  redis: { ops: 420, mem: 180, max: 512, hit: 93, clients: 14, evicted: 0, keys: 0.1 },
  nginx: { rps: 58, active: 34, err: 0.2, p50: 18, p95: 95, out: 12 },
  mysql: { conn: 9, max: 151, qps: 44, hit: 97.5, slow: 0 },
}

const round = (v, d) => Math.round(v * 10 ** d) / 10 ** d
const S = (key) => t(`services.m.${key}`)

/**
 * Metrics of a service by its type.
 * wave — load of the service's hosts relative to usual (1 — as always), null — the host was silent.
 * main — main numbers (the first two show in the list), charts — ready-made charts.
 * A chart has: of — which main number it shows, kind — bars | mirror (otherwise a line),
 * compare — comparing with yesterday makes sense, min — bottom of the scale.
 */
export function typedMetrics(s, wave) {
  const load = s.origin === 'otlp' ? s.load : { ...DEFAULT[s.type], ...LOAD[s.id] }
  const line = (base, key, { amp = 1, noise = 0.12, d = 0, max = Infinity } = {}) =>
    wave.map((w, i) => (w == null ? null : round(Math.min(max, Math.max(0, base * (1 + (w - 1) * amp) * (1 + noiseAt(`${s.id}${key}`, i) * noise))), d)))
  const chart = (id, unit, decimals, series, extra = {}) => ({ id: `${s.id}-${id}`, title: S(id), unit, decimals, series, ...extra })
  const limit = (value, text) => ({ max: value * 1.1, threshold: { value, label: t('services.m.limit', { v: text }) } })
  const level = (r, warn, crit) => (r >= crit ? 'crit' : r >= warn ? 'warn' : 'ok')
  const PER_SEC = t('services.unit.perSec')
  const MS = t('services.unit.ms')

  if (s.type === 'postgres') {
    const active = line(load.conn * 0.32, 'act', { noise: 0.3 })
    const idle = line(load.conn * 0.6, 'idle', { amp: 0.3 })
    const waiting = line(load.conn * 0.08, 'wait', { noise: 0.6 })
    const conn = (lastValue(active) ?? 0) + (lastValue(idle) ?? 0) + (lastValue(waiting) ?? 0)
    const tps = line(load.tps, 'tps')
    const hit = line(load.hit, 'hit', { amp: 0, noise: 0.006, d: 1, max: 100 })
    const size = wave.map((_, i) => round(load.size * (1 - (wave.length - i) * 0.0006), 1))
    return {
      main: [
        { key: 'conn', label: S('connections'), value: num(conn), unit: '', sub: t('services.m.ofMax', { n: load.max }), ratio: conn / load.max, level: level(conn / load.max, 0.75, 0.9) },
        { key: 'tps', label: S('transactions'), value: rate(lastValue(tps)), unit: PER_SEC, sub: S('nowSub') },
        { key: 'hit', label: S('cacheMain'), value: num(lastValue(hit), 1), unit: '%', ratio: (lastValue(hit) ?? 0) / 100, sub: S('cacheSub') },
        { key: 'size', label: S('dbSize'), value: num(lastValue(size), size.at(-1) < 100 ? 1 : 0), unit: t('services.unit.gb'), sub: S('allDbs') },
      ],
      charts: [
        chart('connections', '', 0, [{ name: S('active'), values: active }, { name: S('idle'), values: idle }, { name: S('waiting'), values: waiting }], { of: 'conn', stacked: true, ...limit(load.max, num(load.max)) }),
        chart('transactions', PER_SEC, 0, [{ name: 'commit', values: tps }, { name: 'rollback', values: line(load.tps * 0.006, 'rb', { noise: 0.8, d: 1 }) }], { of: 'tps', compare: true }),
        chart('cacheHit', '%', 1, [{ name: S('fromCache'), values: hit }], { of: 'hit', min: 90, max: 100 }),
        chart('rows', t('services.unit.kPerSec'), 1, [{ name: S('read'), values: line(load.rows, 'rr', { noise: 0.3, d: 1 }) }, { name: S('written'), values: line(load.rows * 0.07, 'rw', { noise: 0.4, d: 1 }) }]),
        chart('slowQueries', '', 0, [{ name: S('over5s'), values: line(load.slow, 'slow', { noise: 1.6 }) }, { name: S('locks'), values: line(load.slow * 0.6, 'lock', { noise: 2 }) }], { kind: 'bars', stacked: true }),
        chart('dbSize', t('services.unit.gb'), 1, [{ name: S('allDbs'), values: size }], { of: 'size' }),
      ],
    }
  }

  if (s.type === 'mysql') {
    const conn = line(load.conn, 'conn', { noise: 0.25 })
    const qps = line(load.qps, 'qps')
    const hit = line(load.hit, 'hit', { amp: 0, noise: 0.01, d: 1, max: 100 })
    const now = lastValue(conn) ?? 0
    return {
      main: [
        { key: 'conn', label: S('connections'), value: num(now), unit: '', sub: t('services.m.ofMax', { n: load.max }), ratio: now / load.max, level: level(now / load.max, 0.75, 0.9) },
        { key: 'qps', label: S('queries'), value: rate(lastValue(qps)), unit: PER_SEC, sub: S('nowSub') },
        { key: 'hit', label: S('cacheMain'), value: num(lastValue(hit), 1), unit: '%', ratio: (lastValue(hit) ?? 0) / 100, sub: S('cacheSub') },
        { key: 'slow', label: S('slowQueries'), value: num(load.slow, 1), unit: PER_SEC, sub: S('nowSub') },
      ],
      charts: [
        chart('connections', '', 0, [{ name: S('open'), values: conn }], { of: 'conn', ...limit(load.max, num(load.max)) }),
        chart('queries', PER_SEC, 0, [{ name: S('read'), values: qps }, { name: S('written'), values: line(load.qps * 0.12, 'w', { noise: 0.4 }) }], { of: 'qps', compare: true }),
        chart('cacheHit', '%', 1, [{ name: S('fromCache'), values: hit }], { of: 'hit', min: 90, max: 100 }),
        chart('slowQueries', PER_SEC, 1, [{ name: S('slowQueries'), values: line(load.slow, 'slow', { noise: 1.6, d: 1 }) }], { of: 'slow', kind: 'bars', stacked: true }),
      ],
    }
  }

  if (s.type === 'redis') {
    const ops = line(load.ops, 'ops')
    const mem = line(load.mem, 'mem', { amp: 0.05, noise: 0.03 })
    const hit = line(load.hit, 'hit', { amp: 0, noise: 0.015, d: 1, max: 100 })
    const used = lastValue(mem) ?? 0
    return {
      main: [
        { key: 'mem', label: S('memoryUsed'), value: bytesMb(used), unit: '', sub: t('services.m.ofMax', { n: bytesMb(load.max) }), ratio: used / load.max, level: level(used / load.max, 0.85, 0.95) },
        { key: 'ops', label: S('commands'), value: rate(lastValue(ops)), unit: PER_SEC, sub: S('nowSub') },
        { key: 'hit', label: S('cacheMain'), value: num(lastValue(hit), 1), unit: '%', ratio: (lastValue(hit) ?? 0) / 100, sub: S('keysFound') },
        { key: 'keys', label: S('keys'), value: num(load.keys, 1), unit: t('services.unit.mln'), sub: S('allDbs') },
      ],
      charts: [
        chart('commands', PER_SEC, 0, [{ name: 'GET', values: line(load.ops * 0.7, 'get') }, { name: 'SET', values: line(load.ops * 0.18, 'set') }, { name: S('others'), values: line(load.ops * 0.12, 'oth') }], { of: 'ops', stacked: true, compare: true }),
        chart('memoryUsed', t('hosts.unit.mb'), 0, [{ name: S('used'), values: mem }], { of: 'mem', bytes: true, ...limit(load.max, bytesMb(load.max)) }),
        chart('cacheHit', '%', 1, [{ name: S('fromCache'), values: hit }], { of: 'hit', min: 90, max: 100 }),
        chart('clients', '', 0, [{ name: S('open'), values: line(load.clients, 'cl', { amp: 0.4 }) }]),
        chart('evicted', PER_SEC, 1, [{ name: S('evicted'), values: line(load.evicted, 'ev') }, { name: S('expired'), values: line(load.ops * 0.004, 'exp', { noise: 0.6, d: 1 }) }]),
      ],
    }
  }

  // Requests: nginx and apps that send OTLP
  const rps = line(load.rps, 'rps')
  const err = line(load.err, 'err', { amp: 0.2, noise: 0.7, d: 2 })
  const p95 = line(load.p95, 'p95', { amp: 0.6, noise: 0.35 })
  const errNow = lastValue(err) ?? 0
  const p95Now = lastValue(p95) ?? 0
  const nginx = s.type === 'nginx'
  const share = (k) => rps.map((v, i) => (v == null ? null : round(v * k * (1 + noiseAt(`${s.id}c${k}`, i) * 0.3), 1)))
  const failed = rps.map((v, i) => (v == null ? null : round((v * err[i]) / 100, 1)))
  return {
    main: [
      { key: 'rps', label: S('requests'), value: rate(lastValue(rps)), unit: PER_SEC, sub: S('nowSub') },
      { key: 'err', label: S('errors'), value: num(errNow, 1), unit: '%', sub: S('errorsSub'), level: level(errNow, 2, 5) },
      { key: 'p95', label: S('latency'), value: num(p95Now), unit: MS, sub: S('p95Sub'), level: level(p95Now, 800, 2000) },
      ...(nginx ? [{ key: 'active', label: S('connections'), value: num(lastValue(line(load.active, 'act'))), unit: '', sub: S('nowSub') }] : []),
    ],
    charts: [
      chart('requestsByCode', PER_SEC, 1, [{ name: '2xx', values: share(0.92) }, { name: '3xx', values: share(0.05) }, { name: '4xx', values: share(0.025) }, { name: '5xx', values: failed }], { of: 'rps', kind: 'bars', stacked: true, compare: true, colors: ['var(--series-1)', 'var(--series-4)', 'var(--status-warn)', 'var(--status-crit)'] }),
      chart('errors', '%', 1, [{ name: '5xx', values: err }], { of: 'err', threshold: { value: 5, label: t('services.m.alertAt', { v: '5 %' }) } }),
      chart('latency', MS, 0, [{ name: 'p95', values: p95 }, { name: 'p50', values: line(load.p50 ?? load.p95 * 0.3, 'p50', { amp: 0.5, noise: 0.25 }) }], { of: 'p95', compare: true }),
      ...(nginx
        ? [
            chart('connections', '', 0, [{ name: S('active'), values: line(load.active, 'act') }], { of: 'active' }),
            chart('traffic', t('hosts.unit.mbit'), 0, [{ name: S('in'), values: line(load.out * 0.08, 'in') }, { name: S('sent'), values: line(load.out, 'out') }], { kind: 'mirror' }),
          ]
        : []),
    ],
  }
}

// ——— Suggested rules: [text key, severity, whether on in the demo] ———
const RULES = {
  postgres: [['down', 'critical', true], ['connections', 'warning', true], ['longQuery', 'warning', true], ['cacheLow', 'warning', false], ['deadlocks', 'warning', false]],
  mysql: [['down', 'critical', true], ['connections', 'warning', true], ['slow', 'warning', false], ['cacheLow', 'warning', false]],
  redis: [['down', 'critical', true], ['memory', 'critical', true], ['evicted', 'warning', true], ['cacheLow', 'warning', false]],
  nginx: [['down', 'critical', true], ['errors', 'critical', true], ['latency', 'warning', false]],
}
export function rulesOf(s) {
  const own = s.metrics === 'on' ? (RULES[s.type] ?? [['errors', 'critical', true], ['latency', 'warning', false]]) : []
  const list = [...(s.origin === 'container' ? [[s.total > 1 ? 'containers' : 'container', 'critical', true], ['restarts', 'warning', true]] : []), ...own]
  return list.map(([key, severity, on]) => ({ key, severity, on, name: t(`services.rule.${key}`) }))
}
