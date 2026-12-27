import { reactive } from 'vue'
import { seeded } from '@/lib/random'
import { HOST_METRICS } from '@/lib/metrics'
import { t } from '@/i18n'
import { byAmount, only } from '@/data/amountMock'

// Demo data. The shape of the objects repeats what the hub's REST API will return,
// so connecting a backend changes only this layer.

export const ORGS = only([
  { id: 'kazami', name: 'Kazami', hosts: byAmount(13, { partial: 4, min: 1, empty: 0, many: 145 }), tint: 'ink' },
  { id: 'acme', name: 'Acme Retail', hosts: 42, tint: 'blue' },
  { id: 'northwind', name: 'Northwind Labs', hosts: 7, tint: 'green' },
  { id: 'orbita', name: t('mock.org.orbita'), hosts: 3, tint: 'orange' },
], { min: ['kazami'], empty: ['kazami'] })

// Reactive: projects can be created and renamed (see useProjects)
export const PROJECTS = reactive(only([
  { id: 'prod', name: 'Production', letter: 'P', tint: 'green' },
  { id: 'stage', name: 'Staging', letter: 'S', tint: 'blue' },
  { id: 'edge', name: 'Edge', letter: 'E', tint: 'orange' },
], { min: ['prod'], empty: ['prod'] }))

// How much the value fluctuates around its usual level
const NOISE = { cpu: 0.42, mem: 0.08, disk: 0.01, net: 0.4, load: 0.4, temp: 0.06 }
export const METRICS = HOST_METRICS.map((m) => ({ ...m, noise: NOISE[m.key] }))

// points — number of points, step — step in minutes, cycles — how many load "waves" in the period
export const PERIODS = [
  { key: '1h', label: t('mock.period.h1'), points: 24, step: 2.5, cycles: 0.6 },
  { key: '6h', label: t('mock.period.h6'), points: 24, step: 15, cycles: 1 },
  { key: '24h', label: t('mock.period.h24'), points: 24, step: 60, cycles: 1 },
  { key: '7d', label: t('mock.period.d7'), points: 28, step: 360, cycles: 1.5 },
]

const host = (id, project, os, arch, cores, ram, containers, base, extra = {}) => ({
  id,
  project,
  os,
  arch,
  cores,
  ramGb: ram,
  containers: { running: containers[0], total: containers[1] },
  base,
  online: true,
  ...extra,
})

export const HOSTS = only([
  host('web-01', 'prod', 'Ubuntu 24.04', 'amd64', 8, 32, [9, 9], { cpu: 34, mem: 58, disk: 41, net: 180, load: 1.9, temp: 54 }),
  host('web-02', 'prod', 'Ubuntu 24.04', 'amd64', 8, 32, [9, 9], { cpu: 29, mem: 55, disk: 40, net: 165, load: 1.6, temp: 52 }),
  host('api-01', 'prod', 'Debian 12', 'amd64', 16, 64, [12, 12], { cpu: 47, mem: 66, disk: 38, net: 240, load: 3.1, temp: 58 }),
  host('db-01', 'prod', 'Debian 12', 'amd64', 16, 128, [3, 3], { cpu: 38, mem: 82, disk: 91, net: 140, load: 2.4, temp: 61 }),
  host('cache-01', 'prod', 'Debian 12', 'amd64', 4, 16, [2, 2], { cpu: 12, mem: 71, disk: 22, net: 310, load: 0.6, temp: 47 }),
  host('worker-01', 'prod', 'Ubuntu 24.04', 'amd64', 16, 32, [14, 15], { cpu: 58, mem: 63, disk: 57, net: 60, load: 4.6, temp: 69 }),
  host('stg-app-01', 'stage', 'Ubuntu 24.04', 'amd64', 4, 16, [11, 12], { cpu: 18, mem: 44, disk: 35, net: 25, load: 0.9, temp: 49 }),
  host('stg-db-01', 'stage', 'Debian 12', 'amd64', 4, 16, [2, 2], { cpu: 9, mem: 52, disk: 48, net: 12, load: 0.4, temp: 45 }),
  host('edge-fra-1', 'edge', 'Alpine 3.20', 'amd64', 2, 4, [6, 6], { cpu: 23, mem: 38, disk: 29, net: 420, load: 1.1, temp: 51 }),
  host('edge-ams-1', 'edge', 'Alpine 3.20', 'amd64', 2, 4, [6, 6], { cpu: 27, mem: 41, disk: 31, net: 390, load: 1.3, temp: 52 }),
  host('edge-sg-1', 'edge', 'Debian 12', 'arm64', 4, 8, [6, 6], { cpu: 41, mem: 47, disk: 33, net: 260, load: 1.7, temp: 63 }),
  host('edge-waw-1', 'edge', 'Debian 12', 'arm64', 4, 8, [6, 6], { cpu: 19, mem: 36, disk: 27, net: 205, load: 0.8, temp: 50 }),
  host('rpi-gw', 'edge', 'Raspberry Pi OS', 'armv7', 4, 2, [0, 3], { cpu: 15, mem: 60, disk: 44, net: 8, load: 0.7, temp: 56 }, { online: false, silentMin: 14 }),
], { partial: ['web-01', 'db-01', 'cache-01', 'stg-app-01'], min: ['cache-01'], empty: [] })

// Host passport: address, tags, uptime and agent version
const HOST_INFO = {
  'web-01': { ip: '10.0.1.11', tags: ['nginx', 'eu-central'], uptimeDays: 41 },
  'web-02': { ip: '10.0.1.12', tags: ['nginx', 'eu-central'], uptimeDays: 41 },
  'api-01': { ip: '10.0.1.21', tags: ['api', 'eu-central'], uptimeDays: 18 },
  'db-01': { ip: '10.0.1.31', tags: ['postgres', 'ssd', 'backup'], uptimeDays: 96 },
  'cache-01': { ip: '10.0.1.41', tags: ['redis'], uptimeDays: 96 },
  'worker-01': { ip: '10.0.1.51', tags: ['jobs', 'eu-central'], uptimeDays: 6 },
  'stg-app-01': { ip: '10.1.0.21', tags: ['staging'], uptimeDays: 3 },
  'stg-db-01': { ip: '10.1.0.31', tags: ['staging', 'postgres'], uptimeDays: 27 },
  'edge-fra-1': { ip: '172.16.1.10', tags: ['edge', 'fra'], uptimeDays: 58 },
  'edge-ams-1': { ip: '172.16.2.10', tags: ['edge', 'ams'], uptimeDays: 58 },
  'edge-sg-1': { ip: '172.16.3.10', tags: ['edge', 'sg', 'arm'], uptimeDays: 12 },
  'edge-waw-1': { ip: '172.16.4.10', tags: ['edge', 'waw', 'arm'], uptimeDays: 12 },
  'rpi-gw': { ip: '192.168.1.2', tags: ['iot', 'office'], uptimeDays: 133, agent: 'v0.4.1' },
}

// ——— Demo of a large fleet ———
// ?fleet=200 in the address adds generated hosts to the fleet, to check
// the dense modes at real volumes; ?fleet=0 brings back the usual set.
// The value is remembered for the session, so it is not lost when you move between pages.
function demoFleetSize() {
  try {
    const param = new URLSearchParams(window.location.search).get('fleet')
    if (param != null) window.sessionStorage.setItem('kazami:fleet', param)
    return Math.min(1000, Math.max(0, Number(window.sessionStorage.getItem('kazami:fleet')) || byAmount(0, { many: 220 })))
  } catch {
    return 0
  }
}

const DEMO_ROLES = [
  // [prefix, project, OS, cores, RAM, containers, base cpu/mem/disk, tags]
  ['app', 'prod', 'Ubuntu 24.04', 16, 64, 14, [46, 68, 52], ['docker', 'eu-central']],
  ['web', 'prod', 'Ubuntu 24.04', 8, 32, 9, [31, 56, 40], ['nginx', 'eu-central']],
  ['api', 'prod', 'Debian 12', 16, 64, 12, [44, 64, 38], ['api', 'eu-central']],
  ['worker', 'prod', 'Ubuntu 24.04', 16, 32, 13, [55, 61, 55], ['jobs']],
  ['db', 'prod', 'Debian 12', 16, 128, 3, [36, 72, 58], ['postgres', 'ssd']],
  ['stg-app', 'stage', 'Ubuntu 24.04', 4, 16, 11, [20, 46, 36], ['staging']],
  ['stg-ci', 'stage', 'Ubuntu 24.04', 8, 32, 14, [28, 52, 44], ['staging', 'ci']],
  ['edge', 'edge', 'Debian 12', 4, 8, 6, [26, 40, 30], ['edge']],
]
const DEMO_CITIES = ['fra', 'ams', 'waw', 'sg', 'nyc', 'lon', 'tky', 'sto', 'mad', 'par']

function demoHosts(count) {
  const out = []
  const counters = {}
  const taken = new Set(HOSTS.map((h) => h.id))
  for (let i = 0; i < count; i++) {
    const rnd = seeded(`demo-host:${i}`)
    const role = DEMO_ROLES[Math.floor(rnd() * DEMO_ROLES.length)]
    const [prefix, project, os, cores, ram, ctrs, [cpu, mem, disk], tags] = role
    // The next free name of a role: web-03, web-04… (web-01/02 are already in the base set)
    let n, city, id
    do {
      n = counters[prefix] = (counters[prefix] ?? 0) + 1
      city = DEMO_CITIES[n % DEMO_CITIES.length]
      id = prefix === 'edge' ? `edge-${city}-${Math.ceil(n / DEMO_CITIES.length)}` : `${prefix}-${String(n).padStart(2, '0')}`
    } while (taken.has(id))
    taken.add(id)
    // A normal host stays below the thresholds, hot and full ones are rare tails
    const jitter = (v, k) => Math.max(1, Math.min(k ? 99 : 86, v * (0.65 + rnd() * 0.6) + k))
    // Tails of the distribution: a few hosts with hot CPU, full disks and silent agents
    const hot = rnd() < 0.05 ? 35 : 0
    const full = rnd() < 0.04 ? 30 : 0
    const silent = rnd() < 0.02
    const stopped = rnd() < 0.1 ? 1 : 0
    const base = {
      cpu: +jitter(cpu, hot).toFixed(1),
      mem: +jitter(mem, 0).toFixed(1),
      disk: +jitter(disk, full).toFixed(1),
      net: Math.round(40 + rnd() * 300),
      load: +((cores * cpu) / 100 * (0.6 + rnd() * 0.8)).toFixed(2),
      temp: Math.round(44 + rnd() * 22),
    }
    out.push({
      host: host(id, project, os, rnd() < 0.15 ? 'arm64' : 'amd64', cores, ram, [ctrs - stopped, ctrs], base, silent ? { online: false, silentMin: Math.round(3 + rnd() * 120) } : {}),
      info: {
        ip: `10.${project === 'prod' ? 2 : project === 'stage' ? 3 : 20}.${Math.floor(i / 250)}.${(i % 250) + 2}`,
        tags: prefix === 'edge' ? [...tags, city] : tags,
        uptimeDays: Math.round(1 + rnd() * 120),
        agent: rnd() < 0.08 ? 'v0.4.1' : 'v0.4.2',
      },
    })
  }
  return out
}

for (const { host: h, info } of demoHosts(demoFleetSize())) {
  HOSTS.push(h)
  HOST_INFO[h.id] = info
}

for (const h of HOSTS) Object.assign(h, { agent: 'v0.4.2', ...HOST_INFO[h.id] })

// status: running | restarting | exited; health: healthy | unhealthy.
// reason and sinceMin — what happened and how many minutes ago (for problem hosts).
const ctr = (name, hostId, compose, image, cpu, memMb, extra = {}) => ({
  id: `${hostId}/${name}`,
  name,
  host: hostId,
  compose,
  image,
  cpu,
  memMb,
  status: 'running',
  health: 'healthy',
  restarts: 0,
  ...extra,
})

const hasHost = (x) => HOSTS.some((h) => h.id === x.host)

export const CONTAINERS = [
  ctr('shop-web', 'web-01', 'shop', 'shop/web:2.14', 18, 640),
  ctr('shop-web', 'web-02', 'shop', 'shop/web:2.14', 16, 610),
  ctr('api-gateway', 'api-01', 'core', 'core/gateway:1.9', 31, 920),
  ctr('billing-api', 'api-01', 'billing', 'billing/api:3.2', 22, 780),
  ctr('postgres', 'db-01', 'db', 'postgres:16', 27, 24000),
  ctr('pgbouncer', 'db-01', 'db', 'bitnami/pgbouncer:1.23', 4, 64),
  ctr('node-exporter', 'db-01', 'monitoring', 'prom/node-exporter:v1.8.2', 1, 22),
  ctr('redis', 'cache-01', 'cache', 'redis:7.4', 6, 9800),
  ctr('node-exporter', 'cache-01', 'monitoring', 'prom/node-exporter:v1.8.2', 1, 20),
  ctr('queue-consumer', 'worker-01', 'jobs', 'jobs/consumer:5.1', 44, 1400, {
    status: 'restarting',
    restarts: 7,
    reason: 'OOMKilled · exit 137',
    sinceMin: 18,
  }),
  ctr('scheduler', 'worker-01', 'jobs', 'jobs/scheduler:5.1', 9, 220),
  ctr('billing-api', 'stg-app-01', 'billing', 'billing/api:3.3-rc1', 5, 640, {
    health: 'unhealthy',
    restarts: 1,
    reason: 'healthcheck: HTTP 503',
    sinceMin: 3,
  }),
  ctr('mailer', 'stg-app-01', 'notify', 'notify/mailer:1.4', 0, 0, {
    status: 'exited',
    reason: 'exit 1 · SMTP: authentication failed',
    sinceMin: 47,
  }),
  ctr('postgres', 'stg-db-01', 'db', 'postgres:17', 6, 2900),
  ctr('postgres-exporter', 'stg-db-01', 'monitoring', 'quay.io/prometheuscommunity/postgres-exporter:v0.17.1', 1, 21),
  ctr('caddy', 'edge-fra-1', 'edge', 'caddy:2.8', 12, 90),
  ctr('caddy', 'edge-sg-1', 'edge', 'caddy:2.8', 16, 95),
].filter(hasHost)

export const ALERTS = [
  { id: 1, name: t('mock.alert.diskFull'), host: 'db-01', project: 'prod', severity: 'critical', state: 'firing', sinceMin: 42, value: '91%' },
  { id: 2, name: t('mock.alert.restartLoop'), host: 'worker-01', project: 'prod', severity: 'warning', state: 'firing', sinceMin: 18, value: t('mock.alert.restarts', { name: 'queue-consumer', n: 7 }, 7) },
  { id: 3, name: t('mock.alert.agentSilent'), host: 'rpi-gw', project: 'edge', severity: 'critical', state: 'firing', sinceMin: 14, value: t('mock.alert.noHeartbeat') },
  { id: 4, name: t('mock.alert.healthFailed'), host: 'stg-app-01', project: 'stage', severity: 'warning', state: 'pending', sinceMin: 3, value: 'billing-api' },
].filter(hasHost)

// Alerts of the generated hosts in the demo fleet: a silent agent and a full disk
for (const h of HOSTS.slice(13)) {
  if (!h.online) {
    ALERTS.push({ id: `demo-${h.id}-agent`, name: t('mock.alert.agentSilent'), host: h.id, project: h.project, severity: 'critical', state: 'firing', sinceMin: h.silentMin, value: t('mock.alert.noHeartbeat') })
  } else if (h.base.disk >= 90) {
    ALERTS.push({ id: `demo-${h.id}-disk`, name: t('mock.alert.diskFull'), host: h.id, project: h.project, severity: 'critical', state: 'firing', sinceMin: 30, value: `${Math.round(h.base.disk)}%` })
  }
}

export const CHANNELS = [
  { id: 'tg', name: 'Telegram', target: '#on-call', ok: true, lastMin: 2 },
  { id: 'slack', name: 'Slack', target: '#infra-alerts', ok: true, lastMin: 18 },
  { id: 'discord', name: 'Discord', target: '#ops', ok: false, error: t('mock.channel.retry', { s: 30 }) },
  { id: 'webhook', name: 'Webhook', target: 'incident.io', ok: true, lastMin: 64 },
]

// External telemetry sources — everything that sends data to the hub besides agents.
// project: null — the source is unknown: its data is stored, but alerts and
// project rights do not apply to it until it is assigned to a project.
// protocol: otlp — sends data itself (push), prometheus — the hub collects it (scrape).
// tags — source tags (from resource attributes or set by hand).
const source = (id, name, protocol, addr, project, signals, lastMin, tags = []) => ({
  id,
  name,
  protocol,
  addr,
  project,
  signals,
  lastMin,
  tags,
})

// Signal labels — only for display
// Signals are identifiers; signalLabel from lib/sources gives the label in the current language
const SIG = { metrics: 'metrics', logs: 'logs', traces: 'traces' }

export const SOURCES = only([
  source('otel-gateway', 'otel-gateway', 'otlp', '10.0.1.20', 'prod', [SIG.metrics, SIG.logs, SIG.traces], 0, ['shop', 'collector']),
  source('prom-federate', 'prom-federate', 'prometheus', '10.0.1.31:9090', 'prod', [SIG.metrics], 1, ['federation']),
  source('blackbox', 'blackbox-exporter', 'prometheus', '10.0.1.32:9115', 'prod', [SIG.metrics], 1, ['uptime', 'http']),
  source('otel-stage', 'otel-stage', 'otlp', '10.1.0.12', 'stage', [SIG.metrics], 2, ['staging']),
  source('edge-vector', 'vector', 'otlp', '172.16.0.5', 'edge', [SIG.logs], 26, ['edge', 'logs']),
  source('otel-collector-10-0-3-14', 'otel-collector', 'otlp', '10.0.3.14', null, [SIG.metrics], 1, [
    'env:dev',
    'team:payments',
  ]),
  source('node-exporter-192-168-1-40', 'node-exporter', 'prometheus', '192.168.1.40:9100', null, [SIG.metrics], 5),
], { partial: ['otel-gateway', 'node-exporter-192-168-1-40'], min: [], empty: [] })

export const UNKNOWN_SOURCES = SOURCES.filter((src) => !src.project)

export const HUB = {
  version: 'v0.4.2',
  url: 'https://hub.kazami.local',
  otlpGrpc: 'hub.kazami.local:4317',
  otlpHttp: 'https://hub.kazami.local:4318',
  agentImage: 'docker.io/mihashiradev/kazami-agent:latest',
  agentChart: 'oci://ghcr.io/kazami/charts/kazami-agent',
  chartVersion: '0.4.2',
  agentManifest: 'https://github.com/kazami/releases/download/v0.4.2/kubernetes-agent.yaml',
  healthy: true,
  tsdbGb: 12.4,
  retentionDays: 30,
  services: 23,
}
