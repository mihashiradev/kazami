// @ts-check
import { computed } from 'vue'
import { useProjects } from './projects'

const { projects } = useProjects()

// Side menu and search: counters and dashboards will appear together with their sections
export function useShell() {
  return { counts: computed(() => ({})), projects, favorites: null }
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
