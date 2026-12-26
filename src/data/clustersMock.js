// Demo clusters: edge servers are joined into a Swarm. All that can be is taken from the same hosts and containers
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

export const CLUSTERS = groups.filter((g) => g.length).map(build)

/** The host's cluster and its place in it */
export function memberOf(hostId) {
  for (const c of CLUSTERS) {
    const node = c.nodes.find((n) => n.id === hostId)
    if (node) return { id: c.id, name: c.name, node }
  }
  return null
}

/** How many containers were running and how many were needed; times — the time of the points */
export function workOf(c, times) {
  const full = c.services.reduce((n, s) => n + s.running, 0)
  const lost = c.services.filter((s) => s.trouble)
  const added = (s, at) => s.nodes.length || at >= Date.now() - s.trouble.sinceMin * MIN
  return {
    running: times.map((at, i) => full + lost.reduce((n, s) => n + (s.nodes.length && at < Date.now() - s.trouble.sinceMin * MIN ? s.trouble.count : 0), 0) - (noiseAt(`${c.id}work`, i) > 0.47 ? 1 : 0)),
    desired: times.map((at) => c.services.reduce((n, s) => n + (!s.trouble || added(s, at) ? s.desired : 0), 0)),
  }
}
