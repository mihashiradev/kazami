// @ts-check
import { computed } from 'vue'
import { useAuth } from './auth'

// Switching and creating organizations will appear with their API, while the hub shows one — the current one
export function useOrganizations() {
  const { org } = useAuth()
  return {
    current: org,
    orgs: computed(() => (org.value ? [org.value] : [])),
    canManage: false,
    select() {},
  }
}
