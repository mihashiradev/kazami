// Containers of the whole fleet for the global list: states, sorting and grouping
// (by host, stack — a Compose project or a Swarm stack, — service, image). The data source (@backend/fleet) prepares the rows.
import { t } from '@/i18n'

/** State for the badge: label and tone */
export function containerState(c) {
  if (c.status === 'unknown') return { label: t('containers.state.unknown'), tone: 'muted', dot: 'off' }
  if (c.status === 'restarting') return { label: t('containers.state.restarting', { n: c.restarts }), tone: 'crit', dot: 'crit' }
  if (c.status === 'exited') return { label: t('containers.state.exited'), tone: 'crit', dot: 'crit' }
  if (c.paused) return { label: t('containers.state.paused'), tone: 'muted', dot: 'off' }
  if (c.status === 'stopped') return { label: t('containers.state.stopped'), tone: 'muted', dot: 'off' }
  if (c.health === 'unhealthy') return { label: 'unhealthy', tone: 'warn', dot: 'warn' }
  return { label: t('containers.state.running'), tone: 'ok', dot: 'ok' }
}

/** Image name and tag: "registry:5000/app:1.2" → "registry:5000/app" and "1.2" */
export function splitImage(image) {
  const name = image.split('@')[0]
  const at = name.lastIndexOf(':')
  if (name.startsWith('sha256:')) return { repo: name.slice(0, 19), tag: '' }
  return at > name.lastIndexOf('/') ? { repo: name.slice(0, at), tag: name.slice(at + 1) } : { repo: name, tag: 'latest' }
}

/** Category for filters and summaries: ok | unhealthy | restarting | exited | stopped | silent */
export function stateKey(c) {
  if (c.status === 'unknown') return 'silent'
  if (c.status === 'running' && c.health === 'unhealthy') return 'unhealthy'
  return c.status === 'running' ? 'ok' : c.status
}

export const STATES = [
  { key: 'ok', label: t('containers.states.ok') },
  { key: 'unhealthy', label: t('containers.states.unhealthy') },
  { key: 'restarting', label: t('containers.states.restarting') },
  { key: 'exited', label: t('containers.states.exited') },
  { key: 'stopped', label: t('containers.states.stopped') },
  { key: 'silent', label: t('containers.states.silent') },
]

const PROBLEM = new Set(['unhealthy', 'restarting', 'exited'])
export const isProblem = (r) => PROBLEM.has(r.stateKey)

// Containers of silent hosts come after running ones: it is the host's problem, not the containers',
// and it already shows in "Hosts"; otherwise dozens of "no data" rows push out real failures.
const RANK = { restarting: 0, exited: 0, unhealthy: 1, ok: 2, silent: 3, stopped: 4 }
const byName = (a, b) =>
  a.name.localeCompare(b.name, 'en', { numeric: true }) || a.host.localeCompare(b.host, 'en', { numeric: true })

const SORTERS = {
  attention: (a, b) => RANK[a.stateKey] - RANK[b.stateKey] || (b.cpuNow ?? -1) - (a.cpuNow ?? -1),
  name: byName,
  host: (a, b) => a.host.localeCompare(b.host, 'en', { numeric: true }) || byName(a, b),
  state: (a, b) => RANK[a.stateKey] - RANK[b.stateKey],
}

export function sortContainers(rows, sort) {
  const sign = sort.dir === 'asc' ? 1 : -1
  return [...rows].sort((a, b) => {
    if (sort.key === 'attention') return SORTERS.attention(a, b) || byName(a, b)
    if (SORTERS[sort.key]) return sign * SORTERS[sort.key](a, b) || byName(a, b)
    const x = a[sort.key]
    const y = b[sort.key]
    if (x == null && y == null) return byName(a, b)
    if (x == null) return 1
    if (y == null) return -1
    return sign * (x - y) || byName(a, b)
  })
}

const serviceName = (r) => (r.service ? [r.compose, r.service].filter(Boolean).join(' / ') : r.serviceId && r.name)

/**
 * Groups. by: none | host | compose | service | image.
 * A service is all its containers: you see at once how many of them are running.
 * Groups with problems are higher, within the same urgency by name.
 * For an image, count different tags: the same program in different versions on different
 * hosts is a common cause of "it works here but not there".
 */
export function groupContainers(rows, by) {
  if (by === 'none') return [{ key: 'all', label: null, rows }]
  const keyOf = {
    host: (r) => r.host,
    compose: (r) => r.compose,
    service: (r) => r.serviceId ?? serviceName(r),
    image: (r) => r.repo,
  }[by]
  const map = new Map()
  for (const r of rows) {
    const k = keyOf(r)
    if (!map.has(k)) map.set(k, [])
    map.get(k).push(r)
  }
  const names = [...map.values()].map((list) => serviceName(list[0]))
  return [...map.entries()]
    .map(([key, list]) => {
      const problems = list.filter(isProblem).length
      const tags = [...new Set(list.map((r) => r.tag))]
      const name = serviceName(list[0])
      // The same service on another host is a separate group, told apart by the host
      const twin = by === 'service' && name && names.filter((x) => x === name).length > 1 && new Set(list.map((r) => r.host)).size === 1
      return {
        key: `${by}:${key}`,
        label: (by === 'service' ? (twin ? `${name} · ${list[0].host}` : name) : key) || t('containers.noCompose'),
        by,
        host: by === 'host' ? { id: list[0].host, status: list[0].hostStatus } : null,
        serviceId: by === 'service' ? list[0].serviceId : null,
        project: by === 'host' || (by === 'service' && list[0].serviceId) ? list[0].project : null,
        rows: list,
        problems,
        hosts: new Set(list.map((r) => r.host)).size,
        tags: by === 'image' ? tags : null,
        cpu: list.reduce((n, r) => n + (r.cpuNow ?? 0), 0),
        mem: list.reduce((n, r) => n + (r.memNow ?? 0), 0),
      }
    })
    .sort((a, b) => b.problems - a.problems || a.label.localeCompare(b.label, 'en', { numeric: true }))
}
