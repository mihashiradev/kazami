// Logs of the whole fleet for the explorer: containers, host system journals
// and OTLP services. This is the demo layer, but built the way the hub response will be:
//   • the "matrix" is how many lines of each level came from each source
//     in each time slice (the histogram and facet counters are built from it);
//   • the lines themselves are generated only for the window being shown,
//     from new to old and with a limit, like a `limit=500` query to the log storage.
// Everything is deterministic: the same window always gives the same lines.
// Incidents from the mocks (OOM, unhealthy, a crashed mailer, a full disk, a silent
// agent) show up in the logs too, and the line flow follows the host CPU load.
import { HOSTS, SOURCES } from '@/data/mock'
import { LOG_FILES } from '@/data/hostLogsMock'
import { CLUSTERS } from '@/data/clustersMock'
import { allContainers } from '@/data/containerRowsMock'
import { projectById } from '@/data/fleetMock'
import { traceBefore } from '@/data/tracesMock'
import { hash, seeded } from '@/lib/random'
import { normalize } from '@/lib/format'
import { BUCKETS, LEVELS } from '@/lib/logFields'

export const PERIOD_MIN = { '1h': 60, '6h': 360, '24h': 1440, '7d': 10080 }
export const SLICES = 360 // slices per period: 10 s for an hour, 28 min for a week
const PER_BUCKET = SLICES / BUCKETS

// ——— Messages ———

const pick = (rnd, arr) => arr[Math.floor(rnd() * arr.length)]
const int = (rnd, a, b) => Math.floor(a + rnd() * (b - a + 1))
const ip = (rnd) => `10.0.${int(rnd, 1, 4)}.${int(rnd, 2, 250)}`
const hex = (rnd, n) => Array.from({ length: n }, () => int(rnd, 0, 15).toString(16)).join('')
const PATHS = ['/', '/catalog', '/api/products?page=2', '/api/cart', '/static/app.js', '/api/session', '/healthz']
const UNITS = ['logrotate.service', 'apt-daily.service', 'docker.service', 'fstrim.service', 'kazami-agent.service']

// rate: lines per minute under normal load, mix: level shares
const KINDS = {
  web: {
    rate: 6,
    mix: { error: 0.02, warn: 0.09, debug: 0 },
    msg: {
      info: (r) => `${ip(r)} "${pick(r, ['GET', 'GET', 'POST'])} ${pick(r, PATHS)} HTTP/1.1" ${pick(r, [200, 200, 304, 201])} ${int(r, 180, 24000)} rt=${(r() * 0.12).toFixed(3)}`,
      warn: (r) => `${ip(r)} "GET ${pick(r, PATHS)} HTTP/1.1" 404 ${int(r, 150, 600)} rt=${(r() * 0.02).toFixed(3)}`,
      error: (r) => `${ip(r)} "GET ${pick(r, PATHS)} HTTP/1.1" 502 ${int(r, 150, 600)} rt=${(r() * 5).toFixed(3)} upstream="app:8080"`,
    },
  },
  api: {
    rate: 4,
    mix: { error: 0.015, warn: 0.06, debug: 0 },
    msg: {
      info: (r) => `request method=${pick(r, ['GET', 'POST', 'PATCH'])} path=${pick(r, ['/v1/invoices', '/v1/customers', '/v1/payments', '/v1/plans'])} status=${pick(r, [200, 200, 201, 204])} duration=${int(r, 4, 90)}ms`,
      warn: (r) => `slow request path=${pick(r, ['/v1/invoices', '/v1/usage'])} duration=${int(r, 800, 2400)}ms`,
      error: (r) => `upstream timeout path=/v1/payments upstream=ledger:5432 after=5000ms request_id=${hex(r, 12)}`,
    },
  },
  postgres: {
    rate: 1.5,
    mix: { error: 0, warn: 0.12, debug: 0 },
    msg: {
      info: (r) =>
        pick(r, [
          `checkpoint complete: wrote ${int(r, 200, 4000)} buffers (${(r() * 3).toFixed(1)}%)`,
          `automatic vacuum of table "shop.public.${pick(r, ['orders', 'sessions', 'events'])}": index scans: 1`,
          `connection authorized: user=app database=shop application_name=${pick(r, ['api', 'worker', 'pgbouncer'])}`,
        ]),
      warn: (r) => `duration: ${int(r, 1000, 4200)} ms  statement: SELECT * FROM orders WHERE created_at > $1`,
    },
  },
  redis: {
    rate: 0.8,
    mix: { error: 0, warn: 0.02, debug: 0 },
    msg: {
      info: (r) => pick(r, [`Accepted ${ip(r)}:${int(r, 40000, 60000)}`, `Background saving started by pid ${int(r, 100, 900)}`, 'DB saved on disk']),
      warn: () => 'WARNING: 10000 clients connected, close to maxclients',
    },
  },
  generic: {
    rate: 0.6,
    mix: { error: 0.004, warn: 0.04, debug: 0.2 },
    msg: {
      info: (r) => `level=info msg="${pick(r, ['scrape completed', 'batch flushed', 'tick', 'config reloaded', 'sent metrics'])}" duration=${int(r, 2, 60)}ms`,
      debug: (r) => `level=debug msg="queue size" size=${int(r, 0, 40)}`,
      warn: (r) => `level=warn msg="retrying request" attempt=${int(r, 1, 3)} err="context deadline exceeded"`,
      error: () => 'level=error msg="export failed" err="connection refused"',
    },
  },
  system: {
    rate: 0.5,
    mix: { error: 0.002, warn: 0.05, debug: 0 },
    msg: {
      info: (r) =>
        pick(r, [
          `systemd[1]: Started ${pick(r, UNITS)}.`,
          `sshd[${int(r, 900, 9000)}]: Accepted publickey for deploy from ${ip(r)} port ${int(r, 40000, 60000)} ssh2`,
          `CRON[${int(r, 900, 9000)}]: (root) CMD (/usr/local/bin/backup.sh)`,
          'systemd-journald[312]: Journal stopped, rotating',
        ]),
      warn: (r) => pick(r, ['kernel: TCP: request_sock_TCP: Possible SYN flooding on port 443', `sshd[${int(r, 900, 9000)}]: Invalid user admin from ${ip(r)}`]),
      error: () => 'kernel: ata1.00: failed command: READ FPDMA QUEUED',
    },
  },
  nginx: {
    rate: 6,
    mix: { error: 0.004, warn: 0.03, debug: 0 },
    msg: {
      info: (r, ts) => webLine(r, pick(r, [200, 200, 200, 304, 201]), ts),
      warn: (r, ts) => webLine(r, 404, ts),
      error: (r, ts) => webLine(r, 502, ts),
    },
  },
  backup: {
    rate: 0.3,
    mix: { error: 0, warn: 0.02, debug: 0 },
    msg: {
      info: (r) => `P00   INFO: ${pick(r, ['archive-push:async command end: completed successfully', `pushed WAL file '0000000100000${hex(r, 3).toUpperCase()}' to the archive`, `backup file /var/lib/postgresql/16/main/base/${int(r, 1, 9)}/${int(r, 16000, 99000)} (${int(r, 1, 900)}MB, ${int(r, 1, 99)}%)`])}`,
      warn: () => 'P00   WARN: a timeline switch has occurred since the last backup, enabling delta checksum',
    },
  },
  cluster: {
    rate: 0.02,
    mix: { error: 0, warn: 1, debug: 0 },
    msg: {
      warn: (r) =>
        pick(r, [
          'FailedScheduling: 0/2 nodes are available: 2 Insufficient memory.',
          'Failed: Failed to pull image "app/worker:2.4.0-rc1": not found',
          'Unhealthy: Readiness probe failed: HTTP probe failed with statuscode: 503',
          'BackOff: Back-off restarting failed container mailer in pod',
        ]),
    },
  },
  service: {
    rate: 5,
    mix: { error: 0.02, warn: 0.05, debug: 0.1 },
    msg: {
      info: (r) => `${pick(r, ['POST', 'GET'])} ${pick(r, ['/api/checkout', '/api/orders', '/api/token', '/api/quote'])} status=200 duration=${int(r, 8, 140)}ms`,
      debug: (r) => `cache ${pick(r, ['hit', 'miss'])} key=${pick(r, ['cart', 'price', 'session'])}:${hex(r, 6)}`,
      warn: (r) => `retry ${int(r, 1, 3)}/3 calling ${pick(r, ['payments', 'inventory'])}: 503`,
      error: (r) => `payment provider timeout after 10s order_id=${int(r, 100000, 999999)}`,
    },
  },

  // ——— Incidents: the same source starts writing differently ———
  oom: {
    rate: 9,
    mix: { error: 0.12, warn: 0.3, debug: 0 },
    msg: {
      info: (r) => pick(r, [`processing job id=${hex(r, 8)} type=${pick(r, ['report.generate', 'export.csv'])}`, 'starting consumer v5.1 concurrency=8 queue=jobs']),
      warn: (r) => `heap usage ${int(r, 86, 97)}% of 1.5 GiB, gc pause ${int(r, 120, 900)}ms`,
      error: () => 'fatal error: runtime: out of memory',
    },
  },
  unhealthy: {
    rate: 6,
    mix: { error: 0.45, warn: 0.25, debug: 0 },
    msg: {
      info: (r) => `request method=GET path=/v1/plans status=200 duration=${int(r, 5, 40)}ms`,
      warn: (r) => `retrying connection to ledger-db:5432 (attempt ${int(r, 2, 9)})`,
      error: () => 'healthcheck GET /healthz → 503: dependency "ledger-db" unreachable',
    },
  },
  smtp: {
    rate: 3,
    mix: { error: 0.6, warn: 0.2, debug: 0 },
    msg: {
      info: () => 'connecting to smtp.mailgun.org:587 (STARTTLS)',
      warn: (r) => `smtp: retry ${int(r, 1, 5)}/5 in 2s`,
      error: (r) => pick(r, ['smtp: 535 5.7.0 Authentication failed', 'fatal: cannot start without SMTP transport']),
    },
  },
  diskfull: {
    rate: 1.2,
    mix: { error: 0.05, warn: 0.5, debug: 0 },
    msg: {
      info: (r) => `systemd[1]: Started ${pick(r, UNITS)}.`,
      warn: (r) => `kazami-agent: filesystem /var/lib/postgresql at ${int(r, 90, 92)}% (threshold 90%)`,
      error: () => 'postgres: WARNING: could not write temporary file: No space left on device',
    },
  },
  oomkill: {
    rate: 1,
    mix: { error: 0.35, warn: 0.2, debug: 0 },
    msg: {
      info: (r) => `systemd[1]: Started ${pick(r, UNITS)}.`,
      warn: () => 'kernel: consumer invoked oom-killer: gfp_mask=0x140cca, order=0, oom_score_adj=0',
      error: (r) => `kernel: Out of memory: Killed process ${int(r, 2000, 9000)} (consumer) total-vm:1612344kB, anon-rss:1572864kB`,
    },
  },
}

/** A line in the common nginx format */
const webTime = (ts) => {
  const [, day, month, year, time] = /^\w+, (\d+) (\w+) (\d+) ([\d:]+)/.exec(new Date(ts).toUTCString()) ?? []
  return `${day}/${month}/${year}:${time} +0000`
}
const webLine = (r, status, ts) =>
  `${ip(r)} - - [${webTime(ts)}] "${pick(r, ['GET', 'GET', 'POST'])} ${pick(r, ['/', '/catalog', '/api/cart', '/api/orders?page=2'])} HTTP/1.1" ${status} ${int(r, 180, 24000)} "https://shop.example.com/" "Mozilla/5.0"`

function containerKind(c) {
  if (/postgres|pgbouncer/.test(c.name)) return 'postgres'
  if (/redis/.test(c.name)) return 'redis'
  if (/api|gateway/.test(c.name)) return 'api'
  if (/web|nginx|caddy|envoy/.test(c.name)) return 'web'
  return 'generic'
}

// ——— Sources ———

function buildSources() {
  const out = []
  const hostSilent = Object.fromEntries(HOSTS.filter((h) => !h.online).map((h) => [h.id, h.silentMin]))

  for (const c of allContainers()) {
    const src = {
      id: `ctr:${c.id}`,
      type: 'container',
      name: c.name,
      host: c.host,
      project: c.hostObj.project,
      compose: c.compose,
      image: c.image,
      link: `/hosts/${c.host}/containers/${c.name}`,
      kind: containerKind(c),
      // Minutes ago after which there are no lines: the container crashed/stopped or the host is silent
      stopMin: c.status === 'exited' || c.status === 'stopped' ? c.sinceMin : hostSilent[c.host] ?? null,
      incident: null,
    }
    if (c.status === 'restarting') src.incident = { kind: 'oom', sinceMin: c.sinceMin }
    if (c.health === 'unhealthy') src.incident = { kind: 'unhealthy', sinceMin: c.sinceMin }
    if (c.status === 'exited') src.incident = { kind: 'smtp', sinceMin: c.sinceMin + 3 }
    out.push(src)
  }

  for (const h of HOSTS) {
    out.push({
      id: `sys:${h.id}`,
      type: 'system',
      name: 'journald',
      host: h.id,
      project: h.project,
      link: `/hosts/${h.id}`,
      kind: 'system',
      stopMin: hostSilent[h.id] ?? null,
      incident: h.id === 'db-01' ? { kind: 'diskfull', sinceMin: 42 } : h.id === 'worker-01' ? { kind: 'oomkill', sinceMin: 18 } : null,
    })
  }

  for (const h of HOSTS) {
    for (const f of LOG_FILES[h.id] ?? []) {
      if (f.code) continue
      out.push({ id: `file:${h.id}:${f.path}`, type: 'file', name: f.name, host: h.id, project: h.project, link: `/hosts/${h.id}`, kind: f.kind, stopMin: hostSilent[h.id] ?? null, incident: null, file: f.path.replace('*', 'access') })
    }
  }

  for (const c of CLUSTERS.filter((x) => x.kind === 'kubernetes')) {
    out.push({ id: `cluster:${c.id}`, type: 'cluster', name: c.name, host: null, project: c.project, link: `/clusters/${c.id}`, kind: 'cluster', stopMin: null, incident: null })
  }

  // OTLP: services that send logs through collectors from "Sources"
  const services = { 'otel-gateway': ['checkout', 'payments', 'auth'], 'edge-vector': ['edge-router'] }
  for (const s of SOURCES) {
    for (const name of services[s.id] ?? []) {
      out.push({
        id: `svc:${name}`,
        type: 'service',
        name,
        host: null,
        via: s.name,
        project: s.project,
        link: `/settings/sources/${s.id}`,
        kind: 'service',
        stopMin: null,
        incident: name === 'payments' ? { kind: 'service', sinceMin: 25, errorBoost: true } : null,
      })
    }
  }

  return out.map((s, idx) => ({ ...s, idx, seed: hash(s.id), project: projectById(s.project) ?? null }))
}

export const LOG_SOURCES = buildSources()

// ——— Counter matrix ———

// A fast "random" value from a number (mulberry32 in one step)
function rand(seed) {
  let t = (seed + 0x6d2b79f5) | 0
  t = Math.imul(t ^ (t >>> 15), 1 | t)
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296
}

const cache = { key: null, matrix: null }

/**
 * Counters by level: counts[(src * SLICES + slice) * 4 + level].
 * Recomputed only when the period changes (the telemetry anchor changes).
 */
export function logMatrix(tel) {
  const period = tel.state.period
  const end = tel.state.anchor.getTime()
  const { points, step } = tel.period.value
  const spanMs = (PERIOD_MIN[period] ?? (points - 1) * step) * 60000 // on "Metrics" the period can be any
  const key = `${spanMs}:${end}`
  if (cache.key === key) return cache.matrix

  const sliceMs = spanMs / SLICES
  const sliceMin = sliceMs / 60000
  const start = end - spanMs
  const counts = new Uint16Array(LOG_SOURCES.length * SLICES * 4)

  for (const src of LOG_SOURCES) {
    const series = src.host ? tel.state.series[src.host]?.cpu : null
    const base = src.host ? HOSTS.find((h) => h.id === src.host)?.base.cpu || 1 : 1
    for (let s = 0; s < SLICES; s++) {
      const minAgo = (SLICES - s) * sliceMin
      if (src.stopMin != null && minAgo < src.stopMin) continue
      const inIncident = src.incident && minAgo <= src.incident.sinceMin + sliceMin
      const kind = KINDS[inIncident && !src.incident.errorBoost ? src.incident.kind : src.kind]
      // The line flow follows the host CPU: a load peak is a log peak
      let factor = 1
      if (series) {
        const i = Math.max(0, Math.min(points - 1, Math.round(points - 1 - minAgo / step)))
        const v = series[i]
        factor = v == null ? 0 : Math.max(0.35, Math.min(2.2, v / base))
      } else {
        factor = 0.8 + 0.4 * Math.sin((s / SLICES) * Math.PI * 4 + (src.seed % 7))
      }
      const seed = (src.seed ^ Math.imul(s + 1, 2654435761)) | 0
      const lambda = kind.rate * sliceMin * factor
      const n = Math.floor(lambda * (0.85 + rand(seed) * 0.3) + rand(seed + 1))
      if (!n) continue
      const boost = inIncident && src.incident.errorBoost ? 6 : 1
      const err = Math.min(n, Math.floor(n * kind.mix.error * boost + rand(seed + 2)))
      const warn = Math.min(n - err, Math.floor(n * kind.mix.warn + rand(seed + 3)))
      const debug = Math.min(n - err - warn, Math.floor(n * kind.mix.debug + rand(seed + 4)))
      const o = (src.idx * SLICES + s) * 4
      counts[o] = err
      counts[o + 1] = warn
      counts[o + 2] = n - err - warn - debug
      counts[o + 3] = debug
    }
  }

  cache.key = key
  cache.matrix = { period, start, end, sliceMs, counts }
  return cache.matrix
}

export const sliceOf = (M, ts) => Math.max(0, Math.min(SLICES - 1, Math.floor((ts - M.start) / M.sliceMs)))

/** Sums by level for the sources in the window [from, to] */
export function totalsBySource(M, from, to) {
  const a = sliceOf(M, from)
  const b = sliceOf(M, to - 1)
  const out = new Array(LOG_SOURCES.length)
  for (const src of LOG_SOURCES) {
    const sum = [0, 0, 0, 0]
    for (let s = a; s <= b; s++) {
      const o = (src.idx * SLICES + s) * 4
      sum[0] += M.counts[o]
      sum[1] += M.counts[o + 1]
      sum[2] += M.counts[o + 2]
      sum[3] += M.counts[o + 3]
    }
    out[src.idx] = sum
  }
  return out
}

/** Histogram over the whole period: [bucket][level] for the selected sources and levels */
export function histogram(M, sources, levelMask) {
  const out = Array.from({ length: BUCKETS }, () => [0, 0, 0, 0])
  for (const src of sources) {
    for (let s = 0; s < SLICES; s++) {
      const o = (src.idx * SLICES + s) * 4
      const b = out[Math.floor(s / PER_BUCKET)]
      for (let l = 0; l < 4; l++) if (levelMask[l]) b[l] += M.counts[o + l]
    }
  }
  return out
}

// ——— Lines ———

/** All lines of a source in one slice, by time */
function sliceLines(M, src, s) {
  const o = (src.idx * SLICES + s) * 4
  const total = M.counts[o] + M.counts[o + 1] + M.counts[o + 2] + M.counts[o + 3]
  if (!total) return []
  const rnd = seeded((src.seed ^ Math.imul(s + 7, 40503)) >>> 0)
  const minAgo = (SLICES - s) * (M.sliceMs / 60000)
  const inIncident = src.incident && minAgo <= src.incident.sinceMin + M.sliceMs / 60000
  const kind = KINDS[inIncident && !src.incident.errorBoost ? src.incident.kind : src.kind]
  const from = M.start + s * M.sliceMs
  const lines = []
  let k = 0
  for (let l = 0; l < 4; l++) {
    const level = LEVELS[l]
    const make = kind.msg[level] ?? kind.msg.info
    for (let n = 0; n < M.counts[o + l]; n++) {
      let ts = from + rnd() * M.sliceMs
      // Programs write to the log in the middle of a request whose trace was sent too
      const trace = src.kind === 'service' ? traceBefore(src.name, ts, level === 'error') : null
      const span = trace && (trace.spans.find((x) => x.service === src.name && level === 'error' && x.status === 'error') ?? trace.spans.find((x) => x.service === src.name))
      if (trace && trace.start >= from) ts = trace.start + Math.min(M.sliceMs, trace.took / 1e6) * rnd()
      lines.push({
        id: `${src.idx}:${s}:${k++}`,
        ts,
        level,
        msg: make(rnd, ts),
        src,
        ...(src.file && { attrs: [['file', src.file]] }),
        ...(span && { attrs: [['trace_id', trace.id], ['span_id', span.id]] }),
      })
    }
  }
  return lines.sort((a, b) => a.ts - b.ts)
}

/**
 * A condition on the line text: all query words must occur, /expression/ must match,
 * -/expression/ must not match. An empty query is null.
 */
export function textMatcher(text) {
  const tests = []
  const rest = text.replace(/(^|\s)(-?)\/(?:\(\?i\))?((?:\\.|[^/\\])+)\/(?=\s|$)/g, (all, space, not, source) => {
    try {
      const re = new RegExp(source, 'iu')
      tests.push((line) => re.test(line.msg) === !not)
      return space
    } catch {
      return all
    }
  })
  const tokens = normalize(rest.trim()).split(/\s+/).filter(Boolean)
  if (tokens.length) {
    tests.push((line) => {
      const hay = normalize(line.msg)
      return tokens.every((tok) => hay.includes(tok))
    })
  }
  return tests.length ? (line) => tests.every((fits) => fits(line)) : null
}

/**
 * Line search from new to old.
 * Returns up to limit lines of the window [from, to]; if text is given, also a histogram
 * of matches over the whole period (it cannot be computed from the matrix).
 * budget limits the number of lines scanned, like the query limit of a storage.
 */
export function scanLogs(M, { sources, levelMask, text = '', match = textMatcher(text), hist: wantHist = !!match, from, to, limit = 500, budget = 150000 }) {
  const hist = wantHist ? Array.from({ length: BUCKETS }, () => [0, 0, 0, 0]) : null
  const lines = []
  let matched = 0
  let scanned = 0
  let complete = true
  let oldest = null

  const top = wantHist ? SLICES - 1 : sliceOf(M, to - 1)
  const bottom = wantHist ? 0 : sliceOf(M, from)

  for (let s = top; s >= bottom; s--) {
    const inWindow = M.start + (s + 1) * M.sliceMs > from && M.start + s * M.sliceMs < to
    if (!wantHist && !inWindow) continue
    if (!wantHist && lines.length >= limit) break
    for (const src of sources) {
      const o = (src.idx * SLICES + s) * 4
      let n = 0
      for (let l = 0; l < 4; l++) if (levelMask[l]) n += M.counts[o + l]
      if (!n) continue
      for (const line of sliceLines(M, src, s)) {
        if (!levelMask[LEVELS.indexOf(line.level)]) continue
        scanned++
        if (match && !match(line)) continue
        if (hist) hist[Math.floor(s / PER_BUCKET)][LEVELS.indexOf(line.level)]++
        if (line.ts >= from && line.ts < to) {
          matched++
          lines.push(line)
        }
      }
    }
    oldest = M.start + s * M.sliceMs
    if (scanned > budget) {
      complete = false
      break
    }
  }

  lines.sort((a, b) => b.ts - a.ts)
  return { lines: lines.slice(0, limit), matched, scanned, complete, hist, oldest }
}

/** Neighboring lines of the same source: what came before and after */
export function contextOf(M, line, around = 12) {
  const s = Number(line.id.split(':')[1])
  const all = []
  for (let k = Math.max(0, s - 4); k <= Math.min(SLICES - 1, s + 4); k++) all.push(...sliceLines(M, line.src, k))
  const at = all.findIndex((l) => l.id === line.id)
  return all.slice(Math.max(0, at - around), at + around + 1)
}
