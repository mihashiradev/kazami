// Demo metrics store for the explorer. Series are built from the same mocks as
// the rest of the interface: host load from telemetry, containers from
// the container list (with an OOM loop, a crashed mailer and a silent rpi-gw),
// the log line counter from the matrix of the log explorer. So the query
// host_disk_usage_percent{host="db-01"} shows the same 91 % as the host page.
//
// Series are generated lazily — only for the metrics that appear in a query,
// and are recalculated when the period changes.
import { HOSTS } from '@/data/mock'
import { CHECKS, tookAt, upAt } from '@/data/checksMock'
import { GPUS, STORAGE } from '@/data/hardwareMock'
import { processSeries } from '@/data/processesMock'
import { allContainers } from '@/data/containerRowsMock'
import { LOG_SOURCES, SLICES, logMatrix } from '@/lib/logStore'
import { hash } from '@/lib/random'
import { t } from '@/i18n'

export const POINTS = 120

// Catalog: type, description, labels and group for the explorer
export const METRIC_CATALOG = [
  { name: 'host_up', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_up'), labels: ['host', 'project', 'os', 'arch'] },
  { name: 'host_cpu_usage_percent', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_cpu_usage_percent'), labels: ['host', 'project', 'os', 'arch'] },
  { name: 'host_memory_usage_percent', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_memory_usage_percent'), labels: ['host', 'project', 'os', 'arch'] },
  { name: 'host_memory_used_bytes', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_memory_used_bytes'), labels: ['host', 'project', 'os', 'arch'] },
  { name: 'host_memory_total_bytes', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_memory_total_bytes'), labels: ['host', 'project', 'os', 'arch'] },
  { name: 'host_disk_usage_percent', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_disk_usage_percent'), labels: ['host', 'project', 'mount'] },
  { name: 'host_load1', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_load1'), labels: ['host', 'project', 'os', 'arch'] },
  { name: 'host_cpu_cores', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_cpu_cores'), labels: ['host', 'project', 'os', 'arch'] },
  { name: 'host_temperature_celsius', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_temperature_celsius'), labels: ['host', 'project'] },
  { name: 'host_storage_health', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_storage_health'), labels: ['host', 'project', 'device', 'kind'] },
  { name: 'host_disk_errors', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_disk_errors'), labels: ['host', 'project', 'device', 'kind'] },
  { name: 'host_disk_wear_percent', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_disk_wear_percent'), labels: ['host', 'project', 'device'] },
  { name: 'host_gpu_usage_percent', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_gpu_usage_percent'), labels: ['host', 'project', 'gpu'] },
  { name: 'host_gpu_memory_used_bytes', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_gpu_memory_used_bytes'), labels: ['host', 'project', 'gpu'] },
  { name: 'host_process_cpu_percent', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_process_cpu_percent'), labels: ['host', 'project', 'process', 'container', 'service'] },
  { name: 'host_process_memory_bytes', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_process_memory_bytes'), labels: ['host', 'project', 'process', 'container', 'service'] },
  { name: 'host_process_count', type: 'gauge', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_process_count'), labels: ['host', 'project', 'process', 'container', 'service'] },
  { name: 'host_network_receive_bytes_total', type: 'counter', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_network_receive_bytes_total'), labels: ['host', 'project', 'device'] },
  { name: 'host_network_transmit_bytes_total', type: 'counter', group: t('metrics.group.hosts'), help: t('metrics.catalog.host_network_transmit_bytes_total'), labels: ['host', 'project', 'device'] },
  { name: 'container_up', type: 'gauge', group: t('metrics.group.containers'), help: t('metrics.catalog.container_up'), labels: ['host', 'project', 'container', 'image', 'compose'] },
  { name: 'container_cpu_usage_percent', type: 'gauge', group: t('metrics.group.containers'), help: t('metrics.catalog.container_cpu_usage_percent'), labels: ['host', 'project', 'container', 'image', 'compose'] },
  { name: 'container_memory_rss_bytes', type: 'gauge', group: t('metrics.group.containers'), help: t('metrics.catalog.container_memory_rss_bytes'), labels: ['host', 'project', 'container', 'image', 'compose'] },
  { name: 'container_memory_limit_bytes', type: 'gauge', group: t('metrics.group.containers'), help: t('metrics.catalog.container_memory_limit_bytes'), labels: ['host', 'project', 'container', 'image', 'compose'] },
  { name: 'container_health_ok', type: 'gauge', group: t('metrics.group.containers'), help: t('metrics.catalog.container_health_ok'), labels: ['host', 'project', 'container', 'image', 'compose'] },
  { name: 'container_restarts_total', type: 'counter', group: t('metrics.group.containers'), help: t('metrics.catalog.container_restarts_total'), labels: ['host', 'project', 'container', 'image', 'compose'] },
  { name: 'probe_success', type: 'gauge', group: t('metrics.group.checks'), help: t('metrics.catalog.probe_success'), labels: ['check', 'target', 'kind', 'from', 'project'] },
  { name: 'probe_duration_seconds', type: 'gauge', group: t('metrics.group.checks'), help: t('metrics.catalog.probe_duration_seconds'), labels: ['check', 'target', 'kind', 'from', 'project'] },
  { name: 'probe_ssl_cert_left_days', type: 'gauge', group: t('metrics.group.checks'), help: t('metrics.catalog.probe_ssl_cert_left_days'), labels: ['check', 'target', 'kind', 'from', 'project'] },
  { name: 'log_lines_total', type: 'counter', group: t('metrics.group.logs'), help: t('metrics.catalog.log_lines_total'), labels: ['host', 'project', 'source', 'type', 'level'] },
  { name: 'http_requests_total', type: 'counter', group: t('metrics.group.otlp'), help: t('metrics.catalog.http_requests_total'), labels: ['service', 'project', 'code'] },
  { name: 'http_request_duration_seconds', type: 'gauge', group: t('metrics.group.otlp'), help: t('metrics.catalog.http_request_duration_seconds'), labels: ['service', 'project', 'quantile'] },
]

export const catalogByName = Object.fromEntries(METRIC_CATALOG.map((m) => [m.name, m]))

/** A metric that the demo made from logs */
export function addLogMetric(entry, generate) {
  METRIC_CATALOG.push(entry)
  catalogByName[entry.name] = entry
  GENERATORS[entry.name] = generate
}
export function dropLogMetric(name) {
  METRIC_CATALOG.splice(METRIC_CATALOG.indexOf(catalogByName[name]), 1)
  delete catalogByName[name]
  delete GENERATORS[name]
  cache.data?.delete(name)
}

// Fast deterministic noise −0.5…0.5
const noise = (key, i) => {
  let t = (hash(key) + Math.imul(i + 1, 2654435761)) | 0
  t = Math.imul(t ^ (t >>> 15), 1 | t)
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296 - 0.5
}

const GiB = 1024 ** 3
const MiB = 1024 ** 2

/** Time of the points and interpolation of telemetry series (24–28 points) to POINTS points */
function timeline(t) {
  const end = t.state.anchor.getTime()
  const p = t.period.value
  const spanMs = (p.points - 1) * p.step * 60000
  const stepMs = spanMs / (POINTS - 1)
  const times = Array.from({ length: POINTS }, (_, i) => end - (POINTS - 1 - i) * stepMs)
  const at = (values, i) => {
    const x = (i / (POINTS - 1)) * (values.length - 1)
    const a = Math.floor(x)
    const b = Math.min(values.length - 1, a + 1)
    const va = values[a]
    const vb = values[b]
    if (va == null || vb == null) return null
    return va + (vb - va) * (x - a)
  }
  return { end, stepMs, times, at, minAgo: (i) => (end - times[i]) / 60000 }
}

const hostLabels = (h) => ({ host: h.id, project: h.project, os: h.os, arch: h.arch })

// ——— Generators by metric ———

function hostGauge(t, T, key, map = (v) => v, extra = () => ({})) {
  return HOSTS.map((h) => {
    const s = t.state.series[h.id]?.[key] ?? []
    const values = Array.from({ length: POINTS }, (_, i) => {
      const v = T.at(s, i)
      if (v == null) return null
      const jitter = key === 'disk' ? 0 : noise(`${h.id}${key}`, i) * (h.base[key] * 0.12)
      return map(Math.max(0, v + jitter), h)
    })
    return { labels: { ...hostLabels(h), ...extra(h) }, values }
  })
}

const silentAfter = (h, T, i) => !h.online && T.minAgo(i) < h.silentMin

const GENERATORS = {
  host_up: (t, T) =>
    HOSTS.map((h) => ({ labels: hostLabels(h), values: T.times.map((_, i) => (silentAfter(h, T, i) ? 0 : 1)) })),
  host_cpu_usage_percent: (t, T) => hostGauge(t, T, 'cpu', (v) => Math.min(100, v)),
  host_memory_usage_percent: (t, T) => hostGauge(t, T, 'mem', (v) => Math.min(100, v)),
  host_memory_used_bytes: (t, T) => hostGauge(t, T, 'mem', (v, h) => (Math.min(100, v) / 100) * h.ramGb * GiB),
  host_memory_total_bytes: (t, T) =>
    HOSTS.map((h) => ({ labels: hostLabels(h), values: T.times.map((_, i) => (silentAfter(h, T, i) ? null : h.ramGb * GiB)) })),
  host_cpu_cores: (t, T) =>
    HOSTS.map((h) => ({ labels: hostLabels(h), values: T.times.map((_, i) => (silentAfter(h, T, i) ? null : h.cores)) })),
  host_load1: (t, T) => hostGauge(t, T, 'load'),
  host_temperature_celsius: (t, T) =>
    hostGauge(t, T, 'temp').map((s) => ({ labels: { host: s.labels.host, project: s.labels.project }, values: s.values })),
  host_disk_usage_percent: (t, T) => {
    const root = hostGauge(t, T, 'disk', (v) => Math.min(100, v)).map((s) => ({
      labels: { host: s.labels.host, project: s.labels.project, mount: '/' },
      values: s.values,
    }))
    // A separate section for Docker where there are containers
    const docker = HOSTS.filter((h) => h.containers.total > 3).map((h) => {
      const base = Math.min(88, h.base.disk * 0.8 + 12)
      return {
        labels: { host: h.id, project: h.project, mount: '/var/lib/docker' },
        values: T.times.map((_, i) => (silentAfter(h, T, i) ? null : base + i * 0.004 + noise(`${h.id}dd`, i) * 0.2)),
      }
    })
    return [...root, ...docker]
  },
  host_storage_health: (t, T) => storage(T, (s) => [[{ kind: s.kind }, 1]]),
  host_disk_errors: (t, T) => storage(T, (s) => Object.entries(s.errors).map(([kind, n]) => [{ kind }, n])),
  host_disk_wear_percent: (t, T) => storage(T, (s) => (s.wearPercent == null ? [] : [[{}, s.wearPercent]])),
  host_gpu_usage_percent: (t, T) => gpus(t, T, (v) => v),
  host_gpu_memory_used_bytes: (t, T) => gpus(t, T, (v, g) => g.memGb * (0.3 + v / 250) * GiB),
  host_process_cpu_percent: (t, T) => processes(t, T, (r) => r.cpu),
  host_process_memory_bytes: (t, T) => processes(t, T, (r) => r.mem.map((v) => (v == null ? null : v * MiB))),
  host_process_count: (t, T) => processes(t, T, (r) => r.cpu.map((v) => (v == null ? null : r.count))),
  host_network_receive_bytes_total: (t, T) => netCounter(t, T, 0.6, 'rx'),
  host_network_transmit_bytes_total: (t, T) => netCounter(t, T, 0.4, 'tx'),

  container_up: (t, T) => containers(t, T, (c, h, i, alive) => (alive ? 1 : 0)),
  container_cpu_usage_percent: (t, T) =>
    containers(t, T, (c, h, i, alive, hostCpu) => {
      if (!alive || hostCpu == null) return null
      const restartBurst = c.status === 'restarting' && T.minAgo(i) < c.sinceMin && i % 4 === 0 ? 2.2 : 1
      return Math.max(0.05, c.cpu * (hostCpu / (h.base.cpu || 1)) * restartBurst * (1 + noise(`${c.id}c`, i) * 0.5))
    }),
  container_memory_rss_bytes: (t, T) =>
    containers(t, T, (c, h, i, alive) => {
      if (!alive) return null
      // Restart loop: memory grows to the limit, the process is killed, all over again
      if (c.status === 'restarting' && T.minAgo(i) < c.sinceMin) {
        const cycle = 3
        return c.memLimitMb * MiB * (0.35 + ((i % cycle) / (cycle - 1)) * 0.64)
      }
      return c.memMb * MiB * (1 + noise(`${c.id}m`, i) * 0.06)
    }),
  container_health_ok: (t, T) =>
    containers(t, T, (c, h, i, alive) => {
      if (!alive) return null
      return c.health === 'unhealthy' && T.minAgo(i) < c.sinceMin ? 0 : 1
    }),
  container_memory_limit_bytes: (t, T) => containers(t, T, (c, h, i, alive) => (alive ? c.memLimitMb * MiB : null)),
  container_restarts_total: (t, T) => {
    // A counter since the agent started; grows by 1 on every restart
    return containers(t, T, (c, h, i, alive) => {
      if (!alive) return null
      const before = c.status === 'restarting' ? 0 : c.restarts
      if (c.status !== 'restarting') return before
      const since = c.sinceMin - T.minAgo(i)
      return since <= 0 ? 0 : Math.min(c.restarts, Math.ceil((since / c.sinceMin) * c.restarts))
    })
  },

  probe_success: (t, T) => probes((c) => T.times.map((at) => upAt(c, at))),
  probe_duration_seconds: (t, T) => probes((c) => tookAt(c, T.times).map((v) => (v == null ? null : v / 1000))),
  probe_ssl_cert_left_days: (t, T) => probes((c) => T.times.map((at) => (c.state === 'paused' ? null : Math.floor((Date.parse(c.cert.to) - at) / 86_400_000))), (c) => c.cert),

  log_lines_total: (t, T) => {
    const M = logMatrix(t)
    const LEVELS = ['error', 'warn', 'info', 'debug']
    const out = []
    for (const src of LOG_SOURCES) {
      for (let l = 0; l < 4; l++) {
        let total = 0
        for (let s = 0; s < SLICES; s++) total += M.counts[(src.idx * SLICES + s) * 4 + l]
        if (!total) continue
        // Running sum of the segments up to the moment of each point
        let acc = (hash(src.id) % 5000) * (l + 1)
        let s = 0
        const values = T.times.map((time) => {
          while (s < SLICES && M.start + (s + 1) * M.sliceMs <= time) acc += M.counts[(src.idx * SLICES + s++) * 4 + l]
          return acc
        })
        out.push({
          labels: { host: src.host ?? '', project: src.project?.id ?? '', source: src.name, type: src.type, level: LEVELS[l] },
          values,
        })
      }
    }
    return out
  },

  http_requests_total: (t, T) => {
    const services = LOG_SOURCES.filter((s) => s.type === 'service')
    const out = []
    for (const svc of services) {
      const rps = { checkout: 42, payments: 18, auth: 65, 'edge-router': 120 }[svc.name] ?? 20
      for (const [code, share] of [['200', 0.955], ['404', 0.03], ['500', 0.01], ['503', 0.005]]) {
        let acc = hash(`${svc.id}${code}`) % 100000
        const values = T.times.map((_, i) => {
          const burst = svc.name === 'payments' && code.startsWith('5') && T.minAgo(i) <= 25 ? 9 : 1
          const wave = 1 + 0.3 * Math.sin((i / POINTS) * Math.PI * 4) + noise(`${svc.id}${code}`, i) * 0.2
          acc += rps * share * burst * wave * (T.stepMs / 1000)
          return Math.round(acc)
        })
        out.push({ labels: { service: svc.name, project: svc.project?.id ?? '', code }, values })
      }
    }
    return out
  },
  http_request_duration_seconds: (t, T) =>
    LOG_SOURCES.filter((s) => s.type === 'service').map((svc) => {
      const base = { checkout: 0.18, payments: 0.42, auth: 0.06, 'edge-router': 0.03 }[svc.name] ?? 0.1
      return {
        labels: { service: svc.name, project: svc.project?.id ?? '', quantile: '0.95' },
        values: T.times.map((_, i) => {
          const slow = svc.name === 'payments' && T.minAgo(i) <= 25 ? 6 : 1
          return base * slow * (1 + noise(`${svc.id}lat`, i) * 0.4)
        }),
      }
    }),
}

/** Series of uptime checks */
const probes = (values, only = () => true) =>
  CHECKS.filter(only).map((c) => ({ labels: { check: c.name, target: c.target, kind: c.kind, from: c.host || 'hub', project: c.project ?? '' }, values: values(c) }))

/** Series of disks and arrays; rows(s) — [labels, value] */
function storage(T, rows) {
  return HOSTS.filter((h) => STORAGE[h.id]).flatMap((h) =>
    STORAGE[h.id].flatMap((s) => rows(s).map(([labels, v]) => ({ labels: { host: h.id, project: h.project, device: s.device, ...labels }, values: T.times.map(() => v) }))),
  )
}

function gpus(t, T, map) {
  return hostGauge(t, T, 'cpu', (v, h) => (GPUS[h.id] ? map(Math.min(100, (v / h.base.cpu) * 58), GPUS[h.id]) : null))
    .filter((s) => GPUS[s.labels.host])
    .map((s) => ({ labels: { host: s.labels.host, project: s.labels.project, gpu: GPUS[s.labels.host].name }, values: s.values }))
}

/** Processes: telemetry points are stretched to the explorer points */
const processes = (t, T, get) => processSeries(t, get).map((s) => ({ ...s, values: T.times.map((_, i) => T.at(s.values, i)) }))

function netCounter(t, T, share, key) {
  return HOSTS.map((h) => {
    const s = t.state.series[h.id]?.net ?? []
    let acc = (hash(h.id + key) % 1000) * GiB
    const values = T.times.map((_, i) => {
      if (silentAfter(h, T, i)) return null
      const mbit = (T.at(s, i) ?? h.base.net) * (1 + noise(`${h.id}${key}`, i) * 0.3)
      acc += ((mbit * 1e6) / 8) * share * (T.stepMs / 1000)
      return acc
    })
    return { labels: { host: h.id, project: h.project, device: 'eth0' }, values }
  })
}

let ctrCache = null
function containers(t, T, valueOf) {
  ctrCache ??= allContainers()
  return ctrCache.map((c) => {
    const h = c.hostObj
    const series = t.state.series[h.id]?.cpu ?? []
    const values = T.times.map((_, i) => {
      const ago = T.minAgo(i)
      const stopped = (c.status === 'exited' || c.status === 'stopped') && ago < c.sinceMin
      const alive = !stopped && !silentAfter(h, T, i)
      if (silentAfter(h, T, i)) return null
      return valueOf(c, h, i, alive, T.at(series, i))
    })
    return {
      labels: { host: c.host, project: h.project, container: c.name, image: c.image, compose: c.compose },
      values,
    }
  })
}

// ——— Storage ———

const cache = { key: null, T: null, data: new Map() }

/** Metric series for the current period: [{ labels, values }] (labels without __name__) */
export function metricStore(t) {
  const key = `${t.state.period}:${t.state.anchor.getTime()}`
  if (cache.key !== key) {
    cache.key = key
    cache.T = timeline(t)
    cache.data = new Map()
  }
  return {
    times: cache.T.times,
    stepMs: cache.T.stepMs,
    has: (name) => name in GENERATORS,
    names: () => Object.keys(GENERATORS),
    series(name) {
      if (!(name in GENERATORS)) return []
      if (!cache.data.has(name)) cache.data.set(name, GENERATORS[name](t, cache.T))
      return cache.data.get(name)
    },
  }
}

/** Label values of a metric — for hints in the editor */
export function labelValues(t, name, label) {
  const values = new Set()
  for (const s of metricStore(t).series(name)) if (s.labels[label]) values.add(s.labels[label])
  return [...values].sort((a, b) => a.localeCompare(b, 'en', { numeric: true }))
}
