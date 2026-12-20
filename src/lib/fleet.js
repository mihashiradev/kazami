// Derived fleet data that several widgets need at once.
import { HOSTS, ALERTS, PROJECTS, CONTAINERS } from '@/data/mock'
import { t } from '@/i18n'

const firing = ALERTS.filter((a) => a.state === 'firing')
const pending = ALERTS.filter((a) => a.state === 'pending')
const alertingHosts = new Set(firing.map((a) => a.host))

const containers = HOSTS.reduce(
  (acc, h) => ({ running: acc.running + h.containers.running, total: acc.total + h.containers.total }),
  { running: 0, total: 0 },
)

// ——— Containers: states across the whole fleet and the list of problems ———
const restarting = CONTAINERS.filter((c) => c.status === 'restarting')
const exited = CONTAINERS.filter((c) => c.status === 'exited')
const unhealthy = CONTAINERS.filter((c) => c.status === 'running' && c.health === 'unhealthy')
const silentHosts = HOSTS.filter((h) => !h.online && h.containers.total)
const silent = silentHosts.reduce((n, h) => n + h.containers.total, 0)

const containerStates = [
  { key: 'ok', label: t('fleet.states.ok'), n: containers.running - unhealthy.length },
  { key: 'unhealthy', label: t('fleet.states.unhealthy'), n: unhealthy.length },
  { key: 'restarting', label: t('fleet.states.restarting'), n: restarting.length },
  { key: 'exited', label: t('fleet.states.exited'), n: exited.length },
  { key: 'silent', label: t('fleet.states.silent'), n: silent },
]
const stopped = containers.total - containerStates.reduce((n, s) => n + s.n, 0)
if (stopped > 0) containerStates.push({ key: 'stopped', label: t('fleet.states.stopped'), n: stopped })

// The higher the rank, the more urgent: a crash and a restart loop matter more than a healthcheck,
// a silent host is a separate row for the whole host.
const containerIssues = [
  ...restarting.map((c) => ({ ...c, kind: 'restarting', rank: 3, badge: t('fleet.badge.restarting', { n: c.restarts }) })),
  ...exited.map((c) => ({ ...c, kind: 'exited', rank: 3, badge: t('fleet.badge.exited') })),
  ...unhealthy.map((c) => ({ ...c, kind: 'unhealthy', rank: 2, badge: t('fleet.badge.unhealthy') })),
  ...silentHosts.map((h) => ({
    id: `silent:${h.id}`,
    kind: 'silent',
    rank: 1,
    host: h.id,
    count: h.containers.total,
    badge: t('fleet.badge.silent'),
    reason: t('fleet.silentReason'),
    sinceMin: h.silentMin,
  })),
].sort((a, b) => b.rank - a.rank || a.sinceMin - b.sinceMin)

export const fleet = {
  hosts: HOSTS,
  online: HOSTS.filter((h) => h.online),
  firing,
  pending,
  containers,
  restarting,
  containerStates,
  containerIssues,
}

export function hostById(id) {
  return HOSTS.find((h) => h.id === id)
}

/** ok | crit | off */
export function hostStatus(hostOrId) {
  const h = typeof hostOrId === 'string' ? hostById(hostOrId) : hostOrId
  if (!h?.online) return 'off'
  return alertingHosts.has(h.id) ? 'crit' : 'ok'
}

export function projectById(id) {
  return PROJECTS.find((p) => p.id === id)
}

export function hostsOfProject(id) {
  return HOSTS.filter((h) => h.project === id)
}

export function alertsOfProject(id) {
  return ALERTS.filter((a) => a.project === id)
}

const SEVERITY_ORDER = { critical: 0, warning: 1 }

/** firing before pending, critical before warnings, newer first */
export function sortAlerts(list) {
  return [...list].sort(
    (a, b) =>
      (a.state === 'firing' ? 0 : 1) - (b.state === 'firing' ? 0 : 1) ||
      SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity] ||
      a.sinceMin - b.sinceMin,
  )
}
