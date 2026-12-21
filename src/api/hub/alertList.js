// @ts-check
import { computed } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { useList } from './list'
import { useProjects } from './projects'
import { can } from '@/lib/rbac'

// Active alerts: needed by the "Alerts" section and also by the menu, hosts and projects
const auth = useAuth()
const { projects } = useProjects()

/** A right in the project, or in the whole organization if there is no project */
export const mayIn = (area, project, level) =>
  project ? can({ perms: projects.value.find((p) => p.id === project)?.permissions }, area, level) : auth.allowed(area, level)
/** A right at least somewhere */
export const mayAnywhere = (area, level) => auth.allowed(area, level) || projects.value.some((p) => mayIn(area, p.id, level))

export const alertList = useList(['alerts'], async (org) =>
  mayAnywhere('alerts', 'read') ? (await api('get', '/orgs/{org}/alerts', { params: { org } })).items : [])

/** How many are firing and not yet acknowledged: by host and project */
export const firing = computed(() => alertList.items.value.filter((a) => a.status === 'firing'))
export const firingByHost = computed(() => {
  /** @type {Record<string, number>} */
  const out = {}
  for (const a of firing.value) if (a.labels.host) out[a.labels.host] = (out[a.labels.host] ?? 0) + 1
  return out
})
