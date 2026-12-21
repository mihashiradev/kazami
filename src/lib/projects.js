// A slice of the fleet by project: hosts, containers, alerts and sources of one project.
import { HOSTS } from '@/data/mock'
import { allContainers } from '@/data/containerRowsMock'
import { isProblemHost } from '@/data/hostRowsMock'
import { isProblem } from './containerRows'

const hostProject = Object.fromEntries(HOSTS.map((h) => [h.id, h.project]))

/** The project that a set of alert or event labels belongs to */
export function projectOfLabels(labels = {}) {
  return labels.project ?? hostProject[labels.host] ?? null
}

export const hostsOf = (id) => HOSTS.filter((h) => h.project === id)

let containersCache = null
export function containersOf(id) {
  containersCache ??= allContainers()
  return containersCache.filter((c) => c.hostObj.project === id)
}

/** Summary for the header, project cards and the "Overview" */
export function projectSummary(id, { alerts = [], sources = [] } = {}) {
  const hosts = hostsOf(id)
  const containers = containersOf(id)
  const own = alerts.filter((a) => projectOfLabels(a.labels) === id)
  const firing = own.filter((a) => a.status === 'firing')
  const ownSources = sources.filter((s) => s.project === id)
  return {
    hosts: hosts.length,
    online: hosts.filter((h) => h.online).length,
    offline: hosts.filter((h) => !h.online).length,
    problemHosts: hosts.filter(isProblemHost).length,
    containers: containers.length,
    running: containers.filter((c) => c.status === 'running').length,
    problemContainers: containers.filter(isProblem).length,
    alerts: own.length,
    firing: firing.length,
    critical: firing.filter((a) => a.rule.severity === 'critical').length,
    pending: own.filter((a) => a.status === 'pending').length,
    acked: own.filter((a) => a.status === 'acked').length,
    silenced: own.filter((a) => a.status === 'silenced').length,
    sources: ownSources.length,
    staleSources: ownSources.filter((s) => s.status === 'stale' || s.status === 'error' || s.status === 'revoked').length,
  }
}

/** Overall project level: crit means a critical alert is firing or a host is out of contact, warn means there are problems */
export function projectLevel(s) {
  if (s.critical || s.offline) return 'crit'
  if (s.firing || s.problemHosts || s.problemContainers || s.staleSources) return 'warn'
  return 'ok'
}
