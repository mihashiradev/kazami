import { computed } from 'vue'
import { useSettings } from '@/composables/useSettings'

const { org } = useSettings().state

/** What the menu shows, services or containers: one for the whole organization, changed in "Settings → General" */
export const workloads = computed({ get: () => org.workloads ?? 'services', set: (v) => (org.workloads = v) })
export const setWorkloads = async (v) => void (workloads.value = v)
