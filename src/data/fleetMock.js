// Demo fleet helpers: project, status and hosts from demo data
import { ALERTS, HOSTS, PROJECTS } from './mock'

const alertingHosts = new Set(ALERTS.filter((a) => a.state === 'firing').map((a) => a.host))

export const hostById = (id) => HOSTS.find((h) => h.id === id)
export const projectById = (id) => PROJECTS.find((p) => p.id === id)
export const hostsOfProject = (id) => HOSTS.filter((h) => h.project === id)

/** ok | crit | off */
export function hostStatus(hostOrId) {
  const h = typeof hostOrId === 'string' ? hostById(hostOrId) : hostOrId
  if (!h?.online) return 'off'
  return alertingHosts.has(h.id) ? 'crit' : 'ok'
}
