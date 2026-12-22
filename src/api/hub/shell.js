// @ts-check
import { computed } from 'vue'
import { alertList, firing } from './alertList'
import { useProjects } from './projects'
import { useSources } from './sources'

const { projects } = useProjects()

// Side menu and search: dashboards will appear together with their section
export function useShell() {
  alertList.use()
  const src = useSources()
  return { counts: computed(() => ({ '/alerts': firing.value.length, '/sources': src.counts.value.unknown })), projects, favorites: null }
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
