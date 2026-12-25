import { computed, ref } from 'vue'
import { useProjects } from '@backend/projects'
import { useAuth } from '@/composables/useAuth'

// The project chosen above the menu: lists on all pages show only it.
// The choice is separate for each organization and lives in this browser. If the project is gone, all are selected.
const KEY = 'kazami:project-scope'
function read() {
  try {
    return JSON.parse(localStorage.getItem(KEY)) ?? {}
  } catch {
    return {}
  }
}
const saved = ref(read())

export function useProjectScope() {
  const { projects } = useProjects()
  const { org } = useAuth()
  const project = computed(() => projects.value.find((p) => p.id === saved.value[org.value?.id]) ?? null)
  return {
    projects,
    project,
    inScope: (id) => !project.value || id === project.value.id,
    /** @param {string | null} id null — all projects */
    pick(id) {
      saved.value = { ...saved.value, [org.value?.id]: id ?? undefined }
      try {
        localStorage.setItem(KEY, JSON.stringify(saved.value))
      } catch {
        // storage is closed: the choice will last until a reload
      }
    },
  }
}
