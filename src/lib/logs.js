// Demo container logs: history for the last minutes and new "live" lines.
// The set of messages depends on what kind of container it is.
import { seeded } from './random'

const pick = (rnd, arr) => arr[Math.floor(rnd() * arr.length)]
const int = (rnd, a, b) => Math.floor(a + rnd() * (b - a + 1))
const ip = (rnd) => `10.0.${int(rnd, 1, 4)}.${int(rnd, 2, 250)}`
const hex = (rnd, n) => Array.from({ length: n }, () => int(rnd, 0, 15).toString(16)).join('')

const PATHS = ['/', '/catalog', '/api/products?page=2', '/api/cart', '/static/app.js', '/api/session', '/healthz']

const KINDS = {
  web: (rnd) => {
    const r = rnd()
    const status = r < 0.86 ? pick(rnd, [200, 200, 200, 304, 201]) : r < 0.97 ? 404 : 502
    const level = status >= 500 ? 'error' : status >= 400 ? 'warn' : 'info'
    return [level, `${ip(rnd)} "${pick(rnd, ['GET', 'GET', 'POST'])} ${pick(rnd, PATHS)} HTTP/1.1" ${status} ${int(rnd, 180, 24000)} rt=${(rnd() * 0.12).toFixed(3)}`]
  },
  api: (rnd) => {
    const r = rnd()
    const path = pick(rnd, ['/v1/invoices', '/v1/customers', '/v1/payments', '/v1/plans', '/v1/usage'])
    if (r < 0.9) return ['info', `request method=${pick(rnd, ['GET', 'POST', 'PATCH'])} path=${path} status=${pick(rnd, [200, 200, 201, 204])} duration=${int(rnd, 4, 90)}ms`]
    if (r < 0.98) return ['warn', `slow request path=${path} duration=${int(rnd, 800, 2400)}ms`]
    return ['error', `upstream timeout path=${path} upstream=ledger:5432 after=5000ms`]
  },
  unhealthy: (rnd) => {
    const r = rnd()
    if (r < 0.45) return ['error', 'healthcheck GET /healthz → 503: dependency "ledger-db" unreachable']
    if (r < 0.7) return ['warn', `retrying connection to ledger-db:5432 (attempt ${int(rnd, 2, 9)})`]
    return ['info', `request method=GET path=/v1/plans status=200 duration=${int(rnd, 5, 40)}ms`]
  },
  postgres: (rnd) => {
    const r = rnd()
    if (r < 0.35) return ['info', `checkpoint complete: wrote ${int(rnd, 200, 4000)} buffers (${(rnd() * 3).toFixed(1)}%); write=${(rnd() * 30).toFixed(3)} s`]
    if (r < 0.6) return ['info', `automatic vacuum of table "shop.public.${pick(rnd, ['orders', 'sessions', 'events'])}": index scans: 1`]
    if (r < 0.85) return ['info', `connection authorized: user=app database=shop application_name=${pick(rnd, ['api', 'worker', 'pgbouncer'])}`]
    return ['warn', `duration: ${int(rnd, 1000, 4200)} ms  statement: SELECT * FROM orders WHERE created_at > $1`]
  },
  redis: (rnd) => {
    const r = rnd()
    if (r < 0.4) return ['info', `Accepted ${ip(rnd)}:${int(rnd, 40000, 60000)}`]
    if (r < 0.7) return ['info', `Background saving started by pid ${int(rnd, 100, 900)}`]
    return ['info', 'DB saved on disk']
  },
  oom: (rnd) => {
    const r = rnd()
    if (r < 0.55) return ['info', `processing job id=${hex(rnd, 8)} type=${pick(rnd, ['report.generate', 'export.csv', 'invoice.render'])}`]
    if (r < 0.8) return ['warn', `heap usage ${int(rnd, 86, 97)}% of 1.5 GiB, gc pause ${int(rnd, 120, 900)}ms`]
    if (r < 0.9) return ['error', 'fatal error: runtime: out of memory']
    return ['info', 'starting consumer v5.1 concurrency=8 queue=jobs']
  },
  generic: (rnd) => {
    const r = rnd()
    if (r < 0.75) return ['info', `level=info msg="${pick(rnd, ['scrape completed', 'batch flushed', 'tick', 'config reloaded', 'sent metrics'])}" duration=${int(rnd, 2, 60)}ms`]
    if (r < 0.95) return ['debug', `level=debug msg="queue size" size=${int(rnd, 0, 40)}`]
    return ['warn', `level=warn msg="retrying request" attempt=${int(rnd, 1, 3)}`]
  },
}

function kindOf(c) {
  if (c.health === 'unhealthy') return 'unhealthy'
  if (c.status === 'restarting') return 'oom'
  if (/postgres|pgbouncer/.test(c.name)) return 'postgres'
  if (/redis/.test(c.name)) return 'redis'
  if (/api|gateway/.test(c.name)) return 'api'
  if (/web|nginx|caddy|envoy/.test(c.name)) return 'web'
  return 'generic'
}

// The last lines of a crashed container explain why it crashed
const EXIT_TAIL = {
  mailer: [
    ['info', 'connecting to smtp.mailgun.org:587 (STARTTLS)'],
    ['error', 'smtp: 535 5.7.0 Authentication failed'],
    ['error', 'fatal: cannot start without SMTP transport'],
    ['info', 'exited with code 1'],
  ],
}

let uid = 0
const line = (ts, [level, msg]) => ({ id: ++uid, ts, level, msg })

/** History for the last ~40 minutes (or up to the moment of the stop) */
export function logHistory(c, count = 160) {
  const rnd = seeded(`logs:${c.id}`)
  const gen = KINDS[kindOf(c)]
  const stopped = ['exited', 'stopped'].includes(c.status)
  const end = Date.now() - (stopped ? c.sinceMin * 60000 : 0)
  const out = []
  let t = end - count * 15000
  for (let i = 0; i < count; i++) {
    t += 5000 + rnd() * 20000
    out.push(line(new Date(Math.min(t, end)), gen(rnd)))
  }
  if (stopped) {
    const tail = EXIT_TAIL[c.name] ?? [['info', 'received SIGTERM, shutting down'], ['info', 'exited with code 0']]
    tail.forEach((l, i) => out.push(line(new Date(end + i * 300), l)))
  }
  return out
}

/** A new line for the live stream */
export function nextLog(c) {
  return line(new Date(), KINDS[kindOf(c)](Math.random))
}

export const isStreaming = (c) => c.status === 'running' || c.status === 'restarting'
