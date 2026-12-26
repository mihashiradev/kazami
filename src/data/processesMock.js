// Processes of the demo hosts: what the container load is made of and what runs next to them.
// Series are on telemetry points, so the list under the charts matches the charts.
import { HOSTS } from '@/data/mock'
import { containersOfHost, containerSeries } from '@/lib/containers'
import { hash, noiseAt } from '@/lib/random'

// [program, number of processes, CPU share, memory share]
const PROGRAMS = {
  'shop/web': [['node', 4, 0.82, 0.9], ['nginx', 5, 0.18, 0.1]],
  'billing/api': [['gunicorn', 9, 0.7, 0.66], ['celery', 4, 0.3, 0.34]],
  'core/gateway': [['gateway', 1, 1, 1]],
  'jobs/consumer': [['python3', 6, 1, 1]],
  'jobs/scheduler': [['python3', 1, 0.8, 0.85], ['supercronic', 1, 0.2, 0.15]],
  'app/worker': [['php', 8, 0.95, 0.94], ['supervisord', 1, 0.05, 0.06]],
  postgres: [['postgres', 41, 1, 1]],
  nginx: [['nginx', 9, 1, 1]],
  redis: [['redis-server', 1, 1, 1]],
}
const programsOf = (image) => {
  const name = image.split(':')[0]
  return PROGRAMS[name] ?? [[name.split('/').at(-1), 1, 1, 1]]
}
// [program, service, CPU, memory MB]
const DAEMONS = [['dockerd', 'docker', 1.8, 96], ['containerd', 'containerd', 1.1, 62], ['systemd-journald', 'systemd-journald', 0.7, 71], ['kazami-agent', 'kazami-agent', 0.9, 34]]
// What causes the spikes: a backup on database hosts, package updates on the rest
const BURSTS = { db: ['restic', 'backup', 620], other: ['apt-get', 'apt-daily-upgrade', 210] }

const median = (list) => [...list].sort((a, b) => a - b)[Math.floor(list.length / 2)] ?? 0
const FLOOR_CPU = 1
const FLOOR_MB = 50

const cache = new Map()
/** All process groups of a host: [{ process, count, container, service, cpu: [], mem: [] }], memory in MB */
export function processRows(host, tel) {
  const base = tel.state.series[host.id]
  if (!base) return []
  const key = `${host.id}:${tel.state.period}:${tel.state.anchor.getTime()}`
  if (cache.has(key)) return cache.get(key)
  const boxes = containersOfHost(host.id).flatMap((c) => {
    const [cpu, mem] = containerSeries(c, host, base, tel.period.value).map((x) => x.series[0].values)
    return programsOf(c.image).map(([process, count, share, memShare]) => ({
      process, count, container: c.name, service: c.service,
      cpu: cpu.map((v) => (v == null ? null : v * share)), mem: mem.map((v) => (v == null ? null : v * memShare)),
    }))
  })
  const own = DAEMONS.map(([process, service, cpu, mem]) => ({
    process, count: 1, container: '', service,
    cpu: base.cpu.map((v, i) => (v == null ? null : cpu * (0.7 + noiseAt(`${host.id}${process}`, i) * 0.8))),
    mem: base.cpu.map((v, i) => (v == null ? null : mem * (0.95 + noiseAt(`${host.id}${process}m`, i) * 0.1))),
  }))
  const usual = median(base.cpu.filter((v) => v != null))
  const [process, service, mem] = BURSTS[host.tags?.some((x) => ['postgres', 'redis'].includes(x)) ? 'db' : 'other']
  const extra = base.cpu.map((v) => (v == null || v < usual * 1.12 ? null : (v - usual) * host.cores * 0.8))
  const rows = [...boxes, ...own, { process, count: 1 + (hash(host.id) % 3), container: '', service, cpu: extra, mem: extra.map((v) => (v == null ? null : mem)) }]
  if (cache.size > 40) cache.clear()
  cache.set(key, rows)
  return rows
}

/** Notable processes over an interval — the same as the hub answers */
export function topProcesses(host, tel, { from, to }, container = '') {
  const { points } = tel.period.value
  const inside = Array.from({ length: points }, (_, i) => i).filter((i) => tel.timeAt(i) >= from && tel.timeAt(i) <= to)
  const at = inside.length ? inside : [Array.from({ length: points }, (_, i) => i).reduce((best, i) => (Math.abs(tel.timeAt(i) - from) < Math.abs(tel.timeAt(best) - from) ? i : best), 0)]
  return processRows(host, tel)
    .filter((r) => !container || r.container === container)
    .map(({ cpu, mem, ...r }) => {
      const now = at.map((i) => cpu[i]).filter((v) => v != null)
      return { ...r, command: '', cpu: now.length ? now.reduce((a, b) => a + b, 0) / at.length : null, memory: Math.max(0, ...at.map((i) => mem[i] ?? 0)) * 1024 ** 2, read: null, write: null }
    })
    .filter((r) => r.cpu != null && (r.cpu >= FLOOR_CPU || r.memory >= FLOOR_MB * 1024 ** 2))
}

/** Series for the metrics explorer and dashboards */
export const processSeries = (tel, get) =>
  HOSTS.flatMap((h) => processRows(h, tel).map((r) => ({ labels: { host: h.id, project: h.project, process: r.process, ...(r.container && { container: r.container }), service: r.service }, values: get(r) })))
