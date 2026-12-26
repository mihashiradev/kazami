// Demo traces: the path of requests through the shop's services. One trace per time slot, the slot number is written at the end of
// the identifier, so any trace — from the list or from a log line — is rebuilt the same
import { HOSTS, SOURCES } from '@/data/mock'
import { EXTRA_SERVICES } from '@/data/servicesMock'
import { containerBy } from '@/lib/containers'
import { hash, seeded } from '@/lib/random'

const EVERY = 30_000 // ms between the requests that the collector kept
const MS = 1e6
const TROUBLE_MIN = 25 // for this many minutes payments cannot reach its database — as in the logs and on the service page

const has = (name) => EXTRA_SERVICES.some((s) => s.name === name) && SOURCES.some((s) => s.id === 'otel-gateway')
const ON = Object.fromEntries(['checkout', 'payments', 'auth'].map((n) => [n, has(n)]))
/** Whether this data set has programs that send traces */
export const HAS_TRACES = Object.values(ON).some(Boolean)
export const hasTraces = (service) => !!ON[service]

const pick = (r, list) => list[Math.floor(r() * list.length)]
const int = (r, a, b) => Math.floor(a + r() * (b - a + 1))
const hex = (r, n) => Array.from({ length: n }, () => int(r, 0, 15).toString(16)).join('')
const kv = (o) => Object.entries(o).map(([k, v]) => [k, String(v)])

// ——— Programs ———
const box = (host, name) => (HOSTS.some((h) => h.id === host) && containerBy(host, name) ? { host, container: name } : {})
const APPS = {
  nginx: { ...box('web-01', 'nginx'), scope: 'nginx', lang: 'cpp', version: '1.27.4' },
  checkout: { scope: '@opentelemetry/instrumentation-http', lang: 'nodejs', version: '2.14.3', count: 3 },
  payments: { scope: 'go.opentelemetry.io/contrib/net/http/otelhttp', lang: 'go', version: '4.1.0', count: 2 },
  auth: { scope: 'opentelemetry.instrumentation.fastapi', lang: 'python', version: '1.27.1', count: 2 },
}

// ——— What a request is made of ———
// step(service, name, kind, own time in ms, details, nested steps); par — nested ones run at the same time
const step = (service, name, kind, own, attrs = {}, kids = [], more = {}) => ({ service, name, kind, own, attrs, kids, ...more })
const http = (method, route, code) => ({ 'http.request.method': method, 'http.route': route, 'http.response.status_code': code })
const sql = (r, service, op, table, own, text, more) =>
  step(service, `${op} ${table}`, 'client', own * (0.7 + r()), { 'db.system.name': 'postgresql', 'db.namespace': service === 'payments' ? 'ledger' : service, 'db.query.text': text, 'server.address': service === 'payments' ? 'ledger-db' : 'db-01', 'server.port': 5432 }, [], more)
const redis = (r, service, op, key) => step(service, op, 'client', 0.3 + r() * 1.4, { 'db.system.name': 'redis', 'db.operation.name': op, 'db.query.text': `${op} ${key}`, 'server.address': 'cache-01', 'server.port': 6379 })
const call = (service, to, method, route, code, own, kids, more) => step(service, method, 'client', own, { 'http.request.method': method, 'url.full': `http://${to}:8080${route}`, 'server.address': to, 'http.response.status_code': code }, kids, more)

const verify = (r, from) => (ON.auth ? [call(from, 'auth', 'POST', '/v1/verify', 200, 0.6 + r(), [step('auth', 'POST /v1/verify', 'server', 1.5 + r() * 3, http('POST', '/v1/verify', 200), [redis(r, 'auth', 'GET', `session:${hex(r, 8)}`)])])] : [])

/** Charging money. During the failure the payments database does not answer: three attempts that time out */
function charge(r, trouble, slow) {
  if (!ON.payments) return []
  const down = trouble && r() < 0.55
  const table = 'INSERT INTO ledger (order_id, amount, currency) VALUES ($1, $2, $3)'
  const waits = [420, 830, 1650].map((ms, i) =>
    sql(r, 'payments', 'INSERT', 'ledger', 0, table, { own: ms * (0.95 + r() * 0.1), error: 'dial tcp 10.0.1.31:5432: i/o timeout', retry: i + 1 }))
  const provider = step('payments', 'POST', 'client', (slow ? 1900 : 170) * (0.6 + r()), { 'http.request.method': 'POST', 'url.full': 'https://api.stripe.com/v1/payment_intents', 'server.address': 'api.stripe.com', 'http.response.status_code': 200 })
  const work = down ? waits : [sql(r, 'payments', 'INSERT', 'ledger', 4, table), provider, sql(r, 'payments', 'UPDATE', 'ledger', 3, 'UPDATE ledger SET state = $1 WHERE id = $2')]
  const failed = down ? { error: 'ledger-db is unavailable: gave up after 3 attempts', exception: 'LedgerUnavailable' } : {}
  return [call('checkout', 'payments', 'POST', '/v1/charges', down ? 503 : 201, 1 + r(), [step('payments', 'POST /v1/charges', 'server', 5 + r() * 6, http('POST', '/v1/charges', down ? 503 : 201), work, failed)], down ? { error: '503 Service Unavailable' } : {})]
}

const REQUESTS = [
  { weight: 5, needs: 'checkout', make: (r) => ['GET', '/api/cart', 200, 'checkout', [...verify(r, 'checkout'), redis(r, 'checkout', 'HGETALL', `cart:${hex(r, 6)}`), step('checkout', 'price cart', 'internal', 2 + r() * 6, { 'cart.items': int(r, 1, 9) })]] },
  { weight: 4, needs: 'checkout', make: (r, trouble) => {
    const slow = r() < 0.12
    const pay = charge(r, trouble, slow)
    const failed = pay.some((x) => x.error)
    const stock = Array.from({ length: int(r, 1, 4) }, () => sql(r, 'checkout', 'SELECT', 'stock', 3, 'SELECT quantity FROM stock WHERE sku = $1 FOR UPDATE'))
    return ['POST', '/api/orders', failed ? 502 : 201, 'checkout', [
      ...verify(r, 'checkout'),
      redis(r, 'checkout', 'HGETALL', `cart:${hex(r, 6)}`),
      step('checkout', 'reserve stock', 'internal', 1 + r() * 2, { 'order.items': stock.length }, stock),
      sql(r, 'checkout', 'INSERT', 'orders', 5, 'INSERT INTO orders (user_id, total, currency) VALUES ($1, $2, $3) RETURNING id'),
      ...pay,
      ...(failed ? [] : [step('checkout', 'publish order.created', 'producer', 1 + r() * 2, { 'messaging.system': 'nats', 'messaging.destination.name': 'order.created' })]),
    ], failed ? { error: 'payment failed: 503 Service Unavailable', exception: 'PaymentError' } : {}]
  } },
  { weight: 3, needs: 'auth', make: (r) => {
    const wrong = r() < 0.07
    return ['POST', '/api/token', wrong ? 401 : 200, 'auth', [sql(r, 'auth', 'SELECT', 'users', 4, 'SELECT id, password_hash FROM users WHERE email = $1'), step('auth', 'check password', 'internal', 58 + r() * 40, { 'password.scheme': 'argon2id' }), ...(wrong ? [] : [redis(r, 'auth', 'SET', `session:${hex(r, 8)}`)])]]
  } },
  { weight: 3, needs: 'checkout', make: (r) => {
    const many = r() < 0.3 // a query for every order — a familiar problem
    const count = many ? int(r, 14, 34) : int(r, 1, 4)
    return ['GET', '/api/orders', 200, 'checkout', [...verify(r, 'checkout'), sql(r, 'checkout', 'SELECT', 'orders', 9, 'SELECT * FROM orders WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2'), ...Array.from({ length: count }, () => sql(r, 'checkout', 'SELECT', 'order_items', many ? 7 : 3, 'SELECT * FROM order_items WHERE order_id = $1'))]]
  } },
  { weight: 2, needs: 'checkout', job: true, make: (r) => ['', 'process order.created', 0, 'checkout', [sql(r, 'checkout', 'UPDATE', 'orders', 4, 'UPDATE orders SET state = $1 WHERE id = $2'), step('checkout', 'send receipt', 'client', 120 + r() * 260, { 'server.address': 'smtp.mailgun.org', 'server.port': 587 })]] },
].filter((x) => ON[x.needs])
const WEIGHT = REQUESTS.reduce((n, x) => n + x.weight, 0)

/** Spans of one request in tree order: time in nanoseconds from its start */
function layout(root, r, traceId) {
  const spans = []
  const instances = {}
  const place = (node, parent, depth, from) => {
    const app = APPS[node.service]
    instances[node.service] ??= `${node.service}-${int(r, 1, app.count ?? 1)}`
    const own = node.own * MS
    const s = {
      id: hex(r, 16), parentId: parent?.id ?? '', depth, gap: false, service: node.service, name: node.name, kind: node.kind,
      status: node.error ? 'error' : '', message: node.error ?? '', offset: Math.round(from), took: 0, own: Math.round(own), project: 'prod', namespace: 'shop',
      host: app.host ?? '', container: app.container ?? '', scope: app.scope,
      attrs: [...kv(node.attrs), ...(node.retry ? [['retry.attempt', String(node.retry)]] : [])],
      resource: kv({ 'service.name': node.service, 'service.namespace': 'shop', 'service.version': app.version, 'service.instance.id': instances[node.service], 'telemetry.sdk.language': app.lang, ...(app.host && { 'host.name': app.host }) }),
      events: [], links: [], dropped: 0,
    }
    spans.push(s)
    let at = from + own * 0.45
    const gap = (own * 0.35) / Math.max(1, node.kids.length)
    for (const kid of node.kids) at = place(kid, s, depth + 1, at) + gap
    const end = Math.round(at + own * (0.55 - (node.kids.length ? 0.35 : 0)))
    s.took = end - s.offset
    if (node.error) {
      s.events.push({ name: 'exception', offset: end - Math.round(own * 0.05), attrs: kv({
        'exception.type': node.exception ?? (node.retry ? 'net.OpError' : 'HTTPError'), 'exception.message': node.error,
        ...(node.exception === 'LedgerUnavailable' && { 'exception.stacktrace': 'LedgerUnavailable: ledger-db is unavailable\n    at ledger.(*Client).Insert (ledger/client.go:118)\n    at charges.(*Service).Create (charges/service.go:74)\n    at charges.(*Handler).Post (charges/http.go:41)' }),
      }) })
    }
    return end
  }
  const took = place(root, null, 0, 0)
  return { id: traceId, took, spans }
}

const made = new Map()
const KEEP = 25_000
/** Trace of slot; null — there was no request at this time */
function traceOf(slot) {
  if (!REQUESTS.length) return null
  if (made.has(slot)) return made.get(slot)
  const r = seeded(hash(`trace:${slot}`))
  const start = slot * EVERY + Math.floor(r() * (EVERY - 5000))
  let at = r() * WEIGHT
  const kind = REQUESTS.find((x) => (at -= x.weight) < 0) ?? REQUESTS[0]
  const trouble = ON.payments && Date.now() - start < TROUBLE_MIN * 60_000
  const [method, route, code, service, kids, failed = {}] = kind.make(r, trouble)
  const app = kind.job
    ? step(service, route, 'consumer', 3 + r() * 4, { 'messaging.system': 'nats', 'messaging.destination.name': 'order.created' }, kids)
    : step(service, `${method} ${route}`, 'server', 3 + r() * 9, { ...http(method, route, code), 'user_agent.original': pick(r, ['ShopApp/5.2 (iOS)', 'ShopApp/5.2 (Android)', 'Mozilla/5.0']) }, kids, failed)
  const root = kind.job || !APPS.nginx.host ? app : step('nginx', `${method} ${route}`, 'server', 0.6 + r(), { ...http(method, route, code), 'client.address': `10.0.${int(r, 1, 4)}.${int(r, 2, 250)}` }, [app], code >= 500 ? { error: `upstream returned ${code}` } : {})
  const id = `${hex(seeded(hash(`trace-id:${slot}`)), 24)}${slot.toString(16).padStart(8, '0')}`
  const trace = { ...layout(root, r, id), start }
  trace.errors = trace.spans.filter((s) => s.status === 'error').length
  trace.services = sharesOf(trace.spans)
  if (made.size >= KEEP) made.clear()
  made.set(slot, trace)
  return trace
}

/** How long each service worked; first — the one where the trace started */
function sharesOf(spans) {
  const own = new Map()
  for (const s of spans) own.set(s.service, (own.get(s.service) ?? 0) + s.own)
  return [...own].map(([service, ns]) => ({ service, own: ns }))
}

/** Traces for the time, newest to oldest */
export function tracesBetween(from, to) {
  const out = []
  for (let slot = Math.floor(to / EVERY); slot >= Math.floor(from / EVERY); slot--) {
    const x = traceOf(slot)
    if (x && x.start >= from && x.start + x.took / MS <= to) out.push(x)
  }
  return out
}

export function traceById(id) {
  const trace = /^[0-9a-f]{32}$/.test(id) ? traceOf(parseInt(id.slice(24), 16)) : null
  return trace?.id === id ? trace : null
}

/** The last trace before this time that the service took part in: log lines link to it */
export function traceBefore(service, ms, wrong = false) {
  const last = Math.floor(ms / EVERY)
  for (let slot = last; slot > last - 60; slot--) {
    const x = traceOf(slot)
    if (x && x.start <= ms && x.spans.some((s) => s.service === service && (!wrong || s.status === 'error'))) return x
  }
  return null
}
