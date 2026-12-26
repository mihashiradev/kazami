import { computed, ref } from 'vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { HOSTS } from '@/data/mock'
import { topProcesses } from '@/data/processesMock'

const FRESH = 'v0.4.2' // from this version on the demo agent collects processes

/** Who was loading the host; what is a function: { host, container?, from, to } or null */
export function useProcesses(what) {
  const tel = useTelemetry()
  const host = computed(() => HOSTS.find((h) => h.id === what()?.host))
  return {
    ready: ref(true),
    busy: ref(false),
    failed: ref(''),
    /** on, args or off; empty means an old agent */
    state: computed(() => (host.value?.agent === FRESH ? 'on' : '')),
    items: computed(() => (host.value?.agent === FRESH && what() ? topProcesses(host.value, tel, what(), what().container) : [])),
  }
}
