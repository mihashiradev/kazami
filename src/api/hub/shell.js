// @ts-check
import { computed } from 'vue'

// Side menu and search: counters, projects and dashboards will appear together with their sections
export function useShell() {
  return { counts: computed(() => ({})), projects: [], favorites: null }
}

/** What is searched besides pages */
export const searchItems = () => []
/** What to show before a query is typed */
export const searchHints = () => []
