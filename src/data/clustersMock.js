// Demo clusters: edge servers are joined into a Swarm, the staging one into Kubernetes. All that can be is taken from the same hosts and containers
import { AMOUNT } from '@/data/amountMock'
import { allContainers } from '@/data/containerRowsMock'
import { HOSTS } from '@/data/mock'
import { noiseAt } from '@/lib/random'

const MIN = 60_000
const SIZE = 24 // servers in the large fleet cluster
const members = HOSTS.filter((h) => h.project === 'edge' && h.id.startsWith('edge'))
const groups = AMOUNT === 'many' ? Array.from({ length: Math.min(3, Math.ceil(members.length / SIZE)) }, (_, i) => members.slice(i * SIZE, (i + 1) * SIZE)) : [members]
const NAMES = ['edge', 'edge-asia', 'edge-us']

/** What is missing: hosts do not see the containers of these services, only the cluster knows about them */
const EXTRA = {
  caddy: { missing: 1, reason: 'image', detail: 'registry-1.docker.io: manifest for caddy:2.9-geo not found', sinceMin: 38, updating: true },
  'geo-cache': { missing: 2, reason: 'no_place', detail: 'insufficient memory on 4 nodes', sinceMin: 126, stack: 'edge', image: 'valkey/valkey:8-alpine', volumes: ['edge_geo-data'] },
}

function build(hosts, k) {
  const name = NAMES[k]
  const boxes = allContainers().filter((c) => c.swarm && hosts.includes(c.hostObj))
  const services = [...new Set(boxes.map((c) => c.service))].map((service) => {
    const list = boxes.filter((c) => c.service === service)
    const more = k ? null : EXTRA[service]
    const good = list.filter((c) => c.stateKey === 'ok').length
    return {
      id: `edge-${list[0].compose}-${service}`, name: service, stack: list[0].compose, mode: list.length === hosts.length ? 'global' : 'replicated', image: list[0].image,
      running: good, desired: list.length + (more?.missing ?? 0), updating: !!more?.updating, volumes: [], nodes: list.map((c) => c.host), trouble: more ? { ...more, count: more.missing } : null,
    }
  })
  if (!k) {
    const { missing, ...x } = EXTRA['geo-cache']
    services.push({ id: 'edge-edge-geo-cache', name: 'geo-cache', mode: 'replicated', running: 0, desired: missing, updating: false, nodes: [], ...x, trouble: { ...x, count: missing } })
  }
  const nodes = hosts.map((h, i) => ({
    id: h.id, name: h.id, host: h.id, role: i < 3 ? 'manager' : 'worker', leader: i === 0, state: h.online ? 'ready' : 'down', availability: i === 5 ? 'drain' : 'active',
    ip: h.ip, version: '28.3.2', cores: h.cores, memGb: h.ramGb, tasks: boxes.filter((c) => c.host === h.id).length,
  }))
  const now = Date.now()
  return {
    id: name, name, kind: 'swarm', version: '28.3.2', project: 'edge', speaker: hosts[0].id, reportedAt: now - 9000, problem: '', nodes, services,
    volumes: services.flatMap((s) => (s.volumes ?? []).map((v) => ({ name: v, service: s.name, serviceId: s.id, nodes: s.nodes }))),
    events: k ? [] : [
      { at: now - 38 * MIN, kind: 'service_short', subject: 'edge_caddy', detail: 'image' },
      { at: now - 39 * MIN, kind: 'service_updated', subject: 'edge_caddy', detail: 'caddy:2.9-geo' },
      { at: now - 126 * MIN, kind: 'service_added', subject: 'edge_geo-cache', detail: 'valkey/valkey:8-alpine' },
      { at: now - 3 * 1440 * MIN, kind: 'node_active', subject: hosts.at(-1).id, detail: '' },
      { at: now - 3 * 1440 * MIN - 22 * MIN, kind: 'node_drain', subject: hosts.at(-1).id, detail: '' },
      { at: now - 12 * 1440 * MIN, kind: 'node_added', subject: hosts.at(-1).id, detail: '' },
    ],
  }
}

const ago = (min) => new Date(Date.now() - min * MIN).toISOString()
const KINDS = { monitoring: 'DaemonSet', postgres: 'StatefulSet' }
/** Pod troubles that the host sees itself */
const POD_TROUBLE = { unhealthy: ['health', 'Readiness probe failed: HTTP probe failed with statuscode: 503'], exited: ['exit', 'exit 1'], restarting: ['exit', 'OOMKilled'] }
const JOBS = [
  { stack: 'db', name: 'pg-backup', image: 'pgbackrest/pgbackrest:2.55', job: { schedule: '0 3 * * *', suspended: false, startedAt: ago(9 * 60), succeededAt: ago(9 * 60 - 4), failed: false } },
  { stack: 'app', name: 'demo-data', image: 'app/fixtures:2.3.0', job: { schedule: '*/30 * * * *', suspended: false, startedAt: ago(14), succeededAt: ago(74), failed: true } },
]

function buildKube(hosts) {
  const boxes = allContainers().filter((c) => c.kubernetes && hosts.includes(c.hostObj) && c.stateKey !== 'stopped')
  const id = (stack, name) => `stage-${stack}-${name}`
  const services = [...new Set(boxes.map((c) => `${c.compose}/${c.service}`))].map((key) => {
    const list = boxes.filter((c) => `${c.compose}/${c.service}` === key)
    const [{ compose: stack, service: name, image }] = list
    const bad = list.find((c) => POD_TROUBLE[c.stateKey])
    const [reason, detail] = POD_TROUBLE[bad?.stateKey] ?? []
    const stuck = name === 'app-worker' && !bad
    return {
      id: id(stack, name), name, stack, kind: KINDS[name] ?? KINDS[stack] ?? 'Deployment', mode: KINDS[stack] ? 'global' : 'replicated', image, job: null, stuck, updating: false, nodes: [...new Set(list.map((c) => c.host))],
      running: list.filter((c) => c.stateKey === 'ok').length, desired: list.length, volumes: [],
      trouble: bad ? { reason, detail, count: 1, sinceMin: bad.sinceMin } : stuck ? { reason: 'image', detail: 'app/worker:2.4.0-rc1: not found', count: 0, sinceMin: 52 } : null,
    }
  })
  const none = { updating: false, stuck: false, nodes: [], running: 0, volumes: [] }
  services.push({ ...none, id: id('app', 'reports'), name: 'reports', stack: 'app', kind: 'Deployment', mode: 'replicated', image: 'app/reports:2.3.0', job: null, desired: 2, trouble: { reason: 'no_place', detail: `0/${hosts.length} nodes are available: ${hosts.length} Insufficient memory.`, count: 2, sinceMin: 17 } })
  for (const j of JOBS) services.push({ ...none, ...j, id: id(j.stack, j.name), kind: 'CronJob', mode: 'cron', desired: 0, trouble: null })
  const nodes = hosts.map((h, i) => ({
    id: h.id, name: h.id, host: h.id, role: i === hosts.length - 1 ? 'manager' : 'worker', leader: false, state: h.online ? 'ready' : 'down', availability: 'active', pressure: [],
    ip: h.ip, version: 'v1.36.4+k3s1', cores: h.cores, memGb: h.ramGb, tasks: boxes.filter((c) => c.host === h.id).length,
  }))
  const volume = (name, stack, service, sizeGb, used, state = 'bound') => {
    const s = services.find((x) => x.id === id(stack, service))
    return s && { name, stack, state, sizeGb, used, class: 'local-path', services: [{ id: s.id, name: service }] }
  }
  const now = Date.now()
  return {
    id: 'staging', name: 'staging', kind: 'kubernetes', version: 'v1.36.4+k3s1', project: 'stage', speaker: '', reportedAt: now - 6000, problem: '', denied: [], twice: [], nodes, services,
    volumes: [volume('data-postgres-0', 'db', 'postgres', 40, 61), volume('registry-cache', 'ops', 'registry-mirror', 20, 88), volume('reports-out', 'app', 'reports', 10, null, 'pending')].filter(Boolean),
    events: [
      { at: now - 17 * MIN, kind: 'service_short', subject: 'app_reports', detail: 'no_place' },
      { at: now - 18 * MIN, kind: 'service_added', subject: 'app_reports', detail: 'app/reports:2.3.0' },
      ...(services.some((s) => s.stuck) ? [{ at: now - 51 * MIN, kind: 'service_stuck', subject: 'app_app-worker', detail: 'image' }, { at: now - 52 * MIN, kind: 'service_updated', subject: 'app_app-worker', detail: 'app/worker:2.4.0-rc1' }] : []),
      { at: now - 6 * 1440 * MIN, kind: 'node_active', subject: hosts[0].id, detail: '' },
      { at: now - 6 * 1440 * MIN - 14 * MIN, kind: 'node_pause', subject: hosts[0].id, detail: '' },
    ],
  }
}

const stand = HOSTS.filter((h) => h.project === 'stage' && h.id.startsWith('stg')).slice(0, SIZE)
export const CLUSTERS = [...groups.filter((g) => g.length).map(build), ...(stand.length ? [buildKube(stand)] : [])]

/** The host's cluster and its place in it */
export function memberOf(hostId) {
  for (const c of CLUSTERS) {
    const node = c.nodes.find((n) => n.id === hostId)
    if (node) return { id: c.id, name: c.name, kind: c.kind, node }
  }
  return null
}

/** How many containers were running and how many were needed; times — the time of the points */
export function workOf(c, times) {
  const full = c.services.reduce((n, s) => n + s.running, 0)
  const lost = c.services.filter((s) => s.trouble)
  const added = (s, at) => s.nodes.length || !s.trouble.sinceMin || at >= Date.now() - s.trouble.sinceMin * MIN
  return {
    running: times.map((at, i) => full + lost.reduce((n, s) => n + (s.nodes.length && at < Date.now() - s.trouble.sinceMin * MIN ? s.trouble.count : 0), 0) - (noiseAt(`${c.id}work`, i) > 0.47 ? 1 : 0)),
    desired: times.map((at) => c.services.reduce((n, s) => n + (!s.trouble || added(s, at) ? s.desired : 0), 0)),
  }
}
