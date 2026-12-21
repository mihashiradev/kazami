// @ts-check
import { computed } from 'vue'
import { alertList, firing } from './alertList'
import { useProjects } from './projects'

const { projects } = useProjects()

// Side menu and search: dashboards and sources will appear together with their sections
export function useShell() {
  alertList.use()
  return { counts: computed(() => ({ '/alerts': firing.value.length })), projects, favorites: null }
}

/** What is searched besides pages */
export const searchItems = () =>
  projects.value.map((p) => ({
    id: `project:${p.id}`,
    group: 'projects',
    title: p.name,
    subtitle: p.description,
    to: `/projects/${p.id}`,
    badge: { letter: p.letter, tint: p.tint },
  }))
/** What to show before a query is typed */
export const searchHints = () => []
