// Containers of a host. Known problem containers come from data/mock,
// the rest are added up to the host's container count from a typical set.
import { CONTAINERS, HOSTS } from '@/data/mock'
import { hash, noiseAt, seeded } from './random'
import { bytesMb } from './format'
import { t } from '@/i18n'

// [name, compose project, image, CPU %, memory MB]
const POOL = [
  ['nginx', 'proxy', 'nginx:1.27-alpine', 3, 48],
  ['node-exporter', 'monitoring', 'prom/node-exporter:v1.8.2', 1, 22],
  ['promtail', 'monitoring', 'grafana/promtail:3.1.1', 2, 64],
  ['cadvisor', 'monitoring', 'gcr.io/cadvisor/cadvisor:v0.49.1', 3, 96],
  ['otel-agent', 'monitoring', 'otel/opentelemetry-collector:0.104.0', 2, 120],
  ['app-worker', 'app', 'app/worker:2.3.0', 8, 380],
  ['app-cron', 'app', 'app/cron:2.3.0', 1, 40],
  ['envoy', 'mesh', 'envoyproxy/envoy:v1.31', 2, 70],
  ['backup', 'ops', 'restic/restic:0.17.0', 1, 30],
  ['registry-mirror', 'ops', 'registry:2.8', 1, 55],
  ['fluent-bit', 'logging', 'fluent/fluent-bit:3.1', 1, 28],
  ['vault-agent', 'security', 'hashicorp/vault:1.17', 1, 45],
  ['redis-sentinel', 'cache', 'redis:7.4', 1, 18],
  ['migrations', 'app', 'app/migrations:2.3.0', 0.2, 12],
  ['healthcheck', 'ops', 'alpine:3.20', 0.2, 8],
]

const niceLimit = (mb) => {
  const steps = [64, 128, 256, 512, 768, 1024, 1536, 2048, 4096, 8192, 16384, 32768]
  return steps.find((s) => s >= mb * 1.5) ?? 65536
}

function build(host) {
  const rnd = seeded(`ctr:${host.id}`)
  const known = CONTAINERS.filter((c) => c.host === host.id)
  const list = known.map((c) => ({
    ...c,
    memLimitMb: c.name === 'queue-consumer' ? 1536 : niceLimit(c.memMb),
  }))

  for (const [name, compose, image, cpu, memMb] of POOL) {
    if (list.length >= host.containers.total) break
    if (list.some((c) => c.name === name)) continue
    list.push({
      id: `${host.id}/${name}`,
      name,
      host: host.id,
      compose,
      image,
      cpu: +(cpu * (0.7 + rnd() * 0.6)).toFixed(1),
      memMb: Math.round(memMb * (0.8 + rnd() * 0.4)),
      memLimitMb: niceLimit(memMb),
      status: 'running',
      health: 'healthy',
      restarts: 0,
    })
  }

  // If fewer are running than there are known problem ones, the rest were stopped by hand
  const notRunning = list.filter((c) => c.status !== 'running').length
  let toStop = host.containers.total - host.containers.running - notRunning
  for (let i = list.length - 1; i >= 0 && toStop > 0 && host.online; i--) {
    if (list[i].status !== 'running') continue
    Object.assign(list[i], { status: 'stopped', reason: t('containers.reason.stoppedManually'), sinceMin: 60 * 26 })
    toStop--
  }

  const swarm = host.project === 'edge' && host.id.startsWith('edge')
  const kube = host.project === 'stage' && host.id.startsWith('stg')
  const letters = (seed, n) => Array.from({ length: n }, (_, i) => 'bcdfghjklmnpqrstvwxz2456789'[hash(`${seed}${i}`) % 27]).join('')
  return list.map((c) => {
    const r = seeded(hash(c.id))
    return {
      ...c,
      status: host.online ? c.status : 'unknown',
      cid: hash(`cid:${c.id}`).toString(16).padStart(8, '0') + hash(`cid2:${c.id}`).toString(16).slice(0, 4),
      // Uptime: long-running ones — a day or more, problem ones — since the failure
      startedMin: c.sinceMin ?? Math.round(60 * 24 * (1 + r() * Math.min(30, host.uptimeDays ?? 10))),
      ports: c.compose === 'proxy' ? ['80:80', '443:443'] : c.name.includes('api') ? ['8080'] : [],
      service: c.name,
      swarm, // in the demo the edge servers form a Swarm and the staging one is Kubernetes
      kubernetes: kube,
      pod: !kube ? '' : c.name === 'postgres' ? 'postgres-0' : c.compose === 'monitoring' ? `${c.name}-${letters(c.id, 5)}` : `${c.name}-${letters(c.image, 9)}-${letters(c.id, 5)}`,
      blocked: !host.online ? 'offline' : swarm ? 'swarm' : kube ? 'kubernetes' : c.name === 'postgres' ? 'label' : host.project === 'prod' ? '' : 'agent',
      restartPolicy: kube || c.compose === 'monitoring' ? 'always' : 'unless-stopped',
      network: kube ? 'pod' : `${c.compose}_default`,
    }
  })
}

const cache = new Map()

export function containersOfHost(hostId) {
  if (!cache.has(hostId)) {
    const host = HOSTS.find((h) => h.id === hostId)
    cache.set(hostId, host ? build(host) : [])
  }
  return cache.get(hostId)
}

export function containerBy(hostId, name) {
  return containersOfHost(hostId).find((c) => c.name === name) ?? null
}

/** Current container load: follows the host's CPU */
export function containerLoad(c, hostCpu, hostBaseCpu) {
  if (!['running', 'restarting'].includes(c.status)) return { cpu: null, memMb: null }
  const factor = hostCpu == null ? 1 : hostCpu / (hostBaseCpu || 1)
  return { cpu: Math.min(100, c.cpu * factor), memMb: c.memMb }
}

const map = (values, fn) => values.map((v, i) => (v == null ? null : fn(v, i)))
const r1 = (v) => Math.round(v * 10) / 10

/**
 * Container series for the period. Before a restart loop memory grows to the limit, then a "sawtooth";
 * a crashed container is a break in the data at the moment of the crash.
 */
export function containerSeries(c, host, hostBase, period) {
  const k = c.id
  const ratio = (v) => v / (host.base.cpu || 1)
  // A stopped one is at zero now, but it worked before it stopped
  const usual = { cpu: c.cpu || 0.9, mem: c.memMb || c.memLimitMb * 0.55 }
  let cpu = map(hostBase.cpu, (v, i) => r1(Math.max(0.05, usual.cpu * ratio(v) * (1 + noiseAt(`${k}cpu`, i) * 0.5))))
  let mem = map(hostBase.cpu, (_, i) => Math.round(usual.mem * (1 + noiseAt(`${k}mem`, i) * 0.06)))
  const share = Math.min(0.25, Math.max(0.02, c.cpu / 40))
  let rx = map(hostBase.net, (v, i) => r1(v * 128 * share * 0.6 * (1 + noiseAt(`${k}rx`, i) * 0.4)))
  let tx = map(hostBase.net, (v, i) => r1(v * 128 * share * 0.4 * (1 + noiseAt(`${k}tx`, i) * 0.4)))
  let read = map(hostBase.cpu, (v, i) => r1(Math.max(0, share * 3 * ratio(v) * (1 + noiseAt(`${k}br`, i)))))
  let write = map(hostBase.cpu, (v, i) => r1(Math.max(0, share * 2 * ratio(v) * (1 + noiseAt(`${k}bw`, i)))))

  if (c.status === 'restarting') {
    // Memory leaks up to the limit, the container is killed (OOM), starts again and hits the limit again
    const last = period.points - 1
    const cut = Math.max(1, last - Math.floor(c.sinceMin / period.step))
    const fresh = (i) => i > cut && (last - i) % 2 === 1
    mem = map(mem, (v, i) => Math.round(i <= cut ? c.memLimitMb * (0.42 + 0.55 * (i / cut) ** 1.6 + noiseAt(`${k}mem`, i) * 0.03) : c.memMb * (fresh(i) ? 0.45 : 1)))
    cpu = map(cpu, (v, i) => (fresh(i) ? r1(v * 2.2) : v))
  }

  if (c.status === 'exited' || c.status === 'stopped') {
    const cut = Math.max(0, period.points - 1 - Math.floor(c.sinceMin / period.step))
    const stop = (arr) => arr.map((v, i) => (i > cut ? null : v))
    ;[cpu, mem, rx, tx, read, write] = [cpu, mem, rx, tx, read, write].map(stop)
  }

  // Kubernetes does not count how much a pod reads from disk: it has no chart for that on the hub either
  return [
    {
      id: 'ctr-cpu',
      title: 'CPU',
      unit: '%',
      decimals: 1,
      series: [{ name: t('containers.chart.usage'), values: cpu }],
    },
    {
      id: 'ctr-mem',
      title: t('hosts.chart.memory'),
      unit: t('hosts.unit.mb'),
      decimals: 0,
      max: c.memLimitMb,
      threshold: { value: c.memLimitMb, label: t('containers.chart.limit', { v: bytesMb(c.memLimitMb) }) },
      series: [{ name: 'RSS', values: mem }],
    },
    {
      id: 'ctr-net',
      title: t('hosts.chart.network'),
      unit: t('hosts.unit.kbps'),
      decimals: 0,
      series: [
        { name: t('containers.chart.rx'), values: rx },
        { name: t('containers.chart.tx'), values: tx },
      ],
    },
    {
      id: 'ctr-io',
      title: t('hosts.chart.disk'),
      unit: t('hosts.unit.mbps'),
      decimals: 1,
      series: [
        { name: t('hosts.chart.read'), values: read },
        { name: t('hosts.chart.write'), values: write },
      ],
    },
  ].slice(0, c.kubernetes ? 3 : 4)
}
