// Containers of the whole fleet for the global list: rows with current load,
// state categories, sorting and grouping (by host, compose project, image).
import { HOSTS } from '@/data/mock'
import { containerLoad, containerState, containersOfHost } from '@/lib/containers'
import { projectById } from '@/lib/fleet'
import { t } from '@/i18n'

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

/** All containers of the fleet (without the current load, it is added in withLoad) */
export function allContainers() {
  return HOSTS.flatMap((h) =>
    containersOfHost(h.id).map((c) => ({
      ...c,
      hostObj: h,
      project: projectById(h.project),
      state: containerState(c),
      stateKey: stateKey(c),
      repo: c.image.split(':')[0],
      tag: c.image.split(':')[1] ?? 'latest',
    })),
  )
}

export function withLoad(c, tel) {
  const load = containerLoad(c, tel.hostValue(c.host, 'cpu'), c.hostObj.base.cpu)
  return {
    ...c,
    cpuNow: load.cpu,
    memNow: load.memMb,
    memRatio: load.memMb == null ? null : load.memMb / c.memLimitMb,
  }
}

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

/**
 * Groups. by: none | host | compose | image.
 * Groups with problems are higher, within the same urgency by name.
 * For an image, count different tags: the same program in different versions on different
 * hosts is a common cause of "it works here but not there".
 */
export function groupContainers(rows, by) {
  if (by === 'none') return [{ key: 'all', label: null, rows }]
  const field = { host: 'host', compose: 'compose', image: 'repo' }[by]
  const map = new Map()
  for (const r of rows) {
    const k = r[field]
    if (!map.has(k)) map.set(k, [])
    map.get(k).push(r)
  }
  return [...map.entries()]
    .map(([key, list]) => {
      const problems = list.filter(isProblem).length
      const tags = [...new Set(list.map((r) => r.tag))]
      return {
        key: `${by}:${key}`,
        label: key,
        by,
        host: by === 'host' ? list[0].hostObj : null,
        project: by === 'host' ? list[0].project : null,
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
