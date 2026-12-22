import { computed } from 'vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { allContainers, withLoad } from '@/data/containerRowsMock'
import { hostRow } from '@/data/hostRowsMock'
import { HOSTS, PROJECTS } from '@/data/mock'

// The same host and container rows as in hub/fleet.js, on demo data
const LOADED = { ready: computed(() => true), failed: computed(() => '') }
const ALL = allContainers()

/** Whether hosts have alerts */
export const hasAlerts = true

export function useFleet() {
  const tel = useTelemetry()
  return {
    ...LOADED,
    projects: computed(() => PROJECTS),
    canAddTo: () => true,
    canAdd: computed(() => true),
    rows: computed(() => {
      void tel.state.updatedAt
      return HOSTS.map((h) => hostRow(h, tel))
    }),
  }
}

export function useFleetContainers() {
  const tel = useTelemetry()
  return {
    ...LOADED,
    rows: computed(() => {
      void tel.state.updatedAt
      return ALL.map((c) => withLoad(c, tel))
    }),
  }
}
