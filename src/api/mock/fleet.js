import { computed, shallowReactive } from 'vue'
import { useSettings } from '@/composables/useSettings'
import { useTelemetry } from '@/composables/useTelemetry'
import { allContainers, withLoad } from '@/data/containerRowsMock'
import { hostRow } from '@/data/hostRowsMock'
import { HOSTS, PROJECTS } from '@/data/mock'
import { containerState, stateKey } from '@/lib/containerRows'
import { sleep } from '@/lib/time'
import { t } from '@/i18n'

// The same host and container rows as in hub/fleet.js, on demo data
const LOADED = { ready: computed(() => true), failed: computed(() => '') }
const ALL = allContainers()

// What has been done to containers in the demo
const changes = shallowReactive({})
const MIN = 60_000
function changed(c) {
  const did = changes[c.id]
  if (!did) return c
  const sinceMin = Math.floor((Date.now() - did.at) / MIN)
  const next = { ...c, ...(did.on ? { status: 'running', health: 'healthy', reason: '' } : { status: 'stopped', reason: t('containers.reason.stopped') }), sinceMin, startedMin: sinceMin }
  return { ...next, state: containerState(next), stateKey: stateKey(next) }
}
export async function actOn(c, kind) {
  await sleep(900)
  changes[c.id] = { on: kind !== 'stop', at: Date.now() }
  useSettings().log(`settings.audit.${kind}Container`, c.name, { host: c.host })
}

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
      return ALL.map((c) => withLoad(changed(c), tel))
    }),
  }
}
