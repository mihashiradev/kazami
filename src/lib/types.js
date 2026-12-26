// Ready program types: Postgres, MySQL, Redis, nginx. Descriptions are shared with the hub: internal/programs/types
import { Database, Globe, Zap } from 'lucide-vue-next'
import mysql from '../../internal/programs/types/mysql.json'
import nginx from '../../internal/programs/types/nginx.json'
import postgres from '../../internal/programs/types/postgres.json'
import redis from '../../internal/programs/types/redis.json'
import { shortGroup } from '@/lib/exporters'
import { bytesMb, bytesText, num } from '@/lib/format'
import { byRatio } from '@/lib/lanes'
import { uid } from '@/lib/dashboards/look'
import { defaultOptions } from '@/lib/dashboards/widgets'
import { partsOf } from '@/lib/logPattern'
import { rate, scrapeError } from '@/lib/sources'
import { t } from '@/i18n'

const ICONS = { postgres: Database, mysql: Database, redis: Zap, nginx: Globe }
/** Programs that have ready charts and rules */
export const TYPES = Object.fromEntries([postgres, mysql, redis, nginx].map((x) => [x.id, { ...x, icon: ICONS[x.id] }]))
export const typeOptions = Object.values(TYPES).map((x) => ({ value: x.id, label: x.label }))

export const typeOfImage = (repo) => Object.values(TYPES).find((x) => x.images.includes(repo.slice(repo.lastIndexOf('/') + 1)))?.id ?? null

/** A ready field pattern for a line, if a familiar program writes it */
export function readyPattern(line) {
  for (const { label, logs } of Object.values(TYPES)) {
    const found = logs.patterns.find((p) => partsOf(p.pattern, line))
    if (found) return { label, pattern: found.pattern }
  }
  return null
}

const M = (key) => t(`services.m.${key}`)
const MB = 1024 ** 2

// ——— Main numbers ———

const NUMBER = {
  count: (v) => [v >= 1e4 ? rate(v) : num(v), ''],
  rate: (v) => [rate(v), t('services.unit.perSec')],
  percent: (v) => [num(v, 1), '%'],
  bytes: (v) => [bytesText(v), ''],
}
/** A number for the list and the page. n comes from the type description, value and max from metrics */
function numberOf(n, value, max) {
  const [text, unit] = NUMBER[n.format](value)
  const ratio = max ? value / max : n.format === 'percent' ? value / 100 : null
  return {
    key: n.key, label: M(n.label), value: text, unit, ratio,
    sub: max ? t('services.m.ofMax', { n: NUMBER[n.format](max)[0] }) : n.sub ? M(n.sub) : '',
    level: max && n.levels ? byRatio(max, ...n.levels)(value) : 'ok',
  }
}
/** values: [{ key, value, max }]; numbers the program does not report are absent from the response */
export const numbersOf = (type, values) =>
  TYPES[type].numbers.flatMap((n) => {
    const found = values.find((x) => x.key === n.key)
    return found?.value == null ? [] : [numberOf(n, found.value, found.max)]
  })

// ——— Charts ———

export const fillExpr = (expr, { filter, by = '', window }) => expr.replaceAll('$filter', () => filter).replaceAll('$by', by).replaceAll('$window', window)

const UNITS = {
  none: () => ({ unit: '' }),
  per_sec: () => ({ unit: t('services.unit.perSec') }),
  percent: () => ({ unit: '%', decimals: 1 }),
  bytes: () => ({ unit: t('hosts.unit.mb'), bytes: true, scale: MB }),
  bytes_rate: () => ({ unit: t('hosts.unit.kbps'), scale: 1024 }),
  seconds: () => ({ unit: t('services.unit.sec'), head: 'max' }),
}
const peakOf = (lists) => lists.reduce((m, list) => list.reduce((a, v) => (v > a ? v : a), m), 0)
const decimalsOf = (unit, peak) => (unit === 'none' || peak >= 100 ? 0 : peak >= 10 ? 1 : 2)

/**
 * A lane of a ready chart.
 * @param {any} type type description
 * @param {any} chart chart from the description
 * @param {{ values: (number | null)[][], limit?: number | null, prev?: (number | null)[] | null }} data values in the order of the description series
 */
export function typeLane(type, chart, { values, limit = null, prev = null }) {
  const { scale = 1, ...unit } = UNITS[chart.unit]()
  const scaled = (list) => (scale === 1 ? list : list.map((v) => (v == null ? null : v / scale)))
  const series = values.map((list, i) => ({ name: chart.series[i].text ?? M(chart.series[i].name), values: scaled(list) }))
  const number = type.numbers.find((n) => n.key === chart.of)
  const max = limit ? limit / scale : null
  const shown = max && (unit.bytes ? bytesMb(max) : num(max))
  const low = chart.min == null ? undefined : series[0].values.reduce((m, v) => (v == null ? m : Math.min(m, Math.floor(v / 10) * 10)), chart.min)
  return {
    id: `${type.id}-${chart.id}`, of: chart.of, title: M(chart.id), decimals: decimalsOf(chart.unit, peakOf(series.map((s) => s.values))), ...unit, series,
    kind: chart.kind, stacked: !!chart.stacked, min: low, max: chart.max, compare: !!chart.compare, prev: prev && scaled(prev),
    ...(max && { threshold: { value: max, label: t('services.m.limit', { v: shown }) }, sub: t('services.m.ofMax', { n: shown }), levelOf: number?.levels && byRatio(max, ...number.levels) }),
  }
}

// ——— Copying a page into dashboards ———

/** A dashboard with the same numbers and charts: filter is the condition that selects the service series */
export function typeDashboard(name, type, filter) {
  const { numbers, charts, label } = TYPES[type]
  const widget = (kind, title, w, h, unit, queries) => ({
    id: uid(), type: kind, title, description: '', w, h, data: { mode: 'promql', queries: queries.map((q) => ({ legend: '', ...q, expr: fillExpr(q.expr, { filter, window: '$window' }) })) }, options: { ...defaultOptions(kind), unit },
  })
  const STAT = { count: 'none', rate: 'per_sec', percent: 'percent', bytes: 'bytes' }
  return {
    title: name, description: t('services.copy.description', { type: label }), tags: [type], icon: TYPES[type].kind === 'web' ? 'globe' : 'database', color: 'navy', variables: [],
    widgets: [
      ...numbers.map((n) => widget('stat', M(n.label), 12 / numbers.length, 2, STAT[n.format], [{ expr: n.expr }])),
      // The last one without a pair takes the full width: a row is not left half empty
      ...charts.map((c, i) => widget('timeseries', M(c.id), i === charts.length - 1 && i % 2 === 0 ? 12 : 6, 4, c.unit, c.series.map((s) => ({ expr: s.expr, legend: s.text ?? M(s.name) })))),
    ],
  }
}

// ——— Connecting ———

const NGINX = { port: 8089, path: '/kazami_status' }
export const newPassword = () => Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, '0')).join('')

/** Access form. box: the program is in a container: the agent knows the address itself, only the port is needed */
export function emptyAccess(type, box) {
  const port = type === 'nginx' ? NGINX.port : TYPES[type].port
  return { type, box, port, address: `127.0.0.1:${port}`, path: NGINX.path, https: false, user: 'kazami', secret: newPassword(), keep: 'hub', secretFile: '', database: '', tls: false, interval: 15 }
}

/** Not every browser understands a database address, so we read it as a regular one */
const urlOf = (url) => new URL(url.replace(/^\w+:/, 'http:'))
export function accessOf(source) {
  const x = source.scrape
  const u = urlOf(x.url)
  const port = Number(u.port || (x.url.startsWith('https:') ? 443 : 80))
  return {
    ...emptyAccess(x.type, !!x.container), port, address: u.port ? u.host : `${u.hostname}:${port}`, path: u.pathname + u.search, https: x.url.startsWith('https:'), interval: source.interval,
    user: x.username ?? '', secret: '', keep: x.secretFile ? 'file' : 'hub', secretFile: x.secretFile ?? '', database: x.type === 'postgres' ? decodeURIComponent(u.pathname.slice(1)) : '', tls: !!x.tls,
  }
}
export const accessValid = (f) => (f.box ? f.port >= 1 && f.port <= 65535 : /^[^\s/@]+$/.test(f.address.trim())) && (f.type === 'nginx' || f.keep === 'hub' || !!f.secretFile.trim())

/**
 * The request body for the hub.
 * @param {ReturnType<typeof emptyAccess>} f
 * @param {{ host: string, container?: string }} place
 */
export function accessBody(f, { host, container }) {
  const web = f.type === 'nginx'
  const where = container ? `${shortGroup(container)}:${f.port}` : f.address.trim()
  const scheme = web ? (f.https ? 'https' : 'http') : TYPES[f.type].scheme
  const path = web ? `/${f.path.trim().replace(/^\/+/, '')}` : f.type === 'postgres' && f.database.trim() ? `/${encodeURIComponent(f.database.trim())}` : ''
  const file = !web && f.keep === 'file' ? f.secretFile.trim() : ''
  const auth = !web && (f.user.trim() || f.secret || file) ? 'basic' : 'none'
  return {
    url: `${scheme}://${where}${path}`, type: f.type, host, ...(container && { container }), intervalS: f.interval, auth,
    ...(auth === 'basic' && { username: f.user.trim(), ...(file ? { secretFile: file } : f.secret && { secret: f.secret }) }),
    ...(!web && f.tls && { tls: true }),
  }
}

const quoted = (s) => s.replaceAll('\\', '\\\\').replaceAll("'", "\\'")
/** What to run so that the program lets its statistics be read */
export function accessCode({ type, box, user, secret, port, address, path }) {
  const name = user.trim() || 'kazami'
  const word = secret || t('services.connect.yourPassword')
  if (type === 'postgres') return `CREATE USER "${name.replaceAll('"', '""')}" WITH PASSWORD '${word.replaceAll("'", "''")}';\nGRANT pg_monitor TO "${name.replaceAll('"', '""')}";`
  if (type === 'mysql') return `CREATE USER '${quoted(name)}'@'%' IDENTIFIED BY '${quoted(word)}' WITH MAX_USER_CONNECTIONS 3;\nGRANT PROCESS, REPLICATION CLIENT ON *.* TO '${quoted(name)}'@'%';`
  if (type === 'redis') return `ACL SETUSER ${name} on >${word} -@all +ping +info +config|get +slowlog +latency`
  const nets = box ? ['127.0.0.1', '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16'] : ['127.0.0.1']
  return ['server {', `  listen ${box ? port : address.trim()};`, `  location = /${path.trim().replace(/^\/+/, '')} {`, '    stub_status;', '    access_log off;', ...nets.map((n) => `    allow ${n};`), '    deny all;', '  }', '}'].join('\n')
}
/** How to open the database console in the container */
export function consoleCode(type, container, image) {
  const other = /mariadb/.test(image) ? 'mariadb' : /valkey/.test(image) ? 'valkey-cli' : null
  const program = { postgres: 'psql -U postgres', mysql: `${other ?? 'mysql'} -uroot -p`, redis: other ?? 'redis-cli' }[type]
  return program ? `docker exec -it ${container} ${program}` : ''
}

// The answer to these refusals is in the wizard itself, for the rest it is the same as for any source
const OWN = ['refused', 'password', 'grant']
export const accessError = (scrape) => (OWN.includes(scrape.lastCode) ? t(`services.connect.error.${scrape.lastCode}`, { address: urlOf(scrape.url).host, user: scrape.username, type: TYPES[scrape.type].label }) : scrapeError(scrape))
