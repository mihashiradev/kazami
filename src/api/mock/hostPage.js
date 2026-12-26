import { computed } from 'vue'
import { actOn, useFleet, useFleetContainers } from './fleet'
import { useHostLogs } from './hostLogs'
import { useServices } from './services'
import { ALERTS } from '@/data/mock'
import { useTelemetry } from '@/composables/useTelemetry'
import { sortServices } from '@/lib/services'
import { STORAGE } from '@/data/hardwareMock'
import { containerCharts, containerEvents, hostCharts, incidentOf, logBars, pagePoints } from '@/data/laneMock'

// Host and container pages on demo data. The shape is the same as in hub/hostPage.js

const found = (row) => ({
  state: computed(() => (row.value ? 'ready' : 'missing')),
  failed: computed(() => ''),
  renamed: computed(() => null),
})

export function useHostPage(id) {
  const tel = useTelemetry()
  const { rows } = useFleet()
  const all = useFleetContainers()
  const services = useServices().rows
  const row = computed(() => rows.value.find((r) => r.id === id()) ?? null)
  return {
    ...found(row),
    row,
    points: pagePoints(tel),
    sections: computed(() => hostCharts(row.value.host, tel)),
    /** Log lines of the host and its containers per bar; null — no logs */
    logs: computed(() => logBars(tel, (x) => x.host === id())),
    storage: computed(() => (row.value?.host.online && STORAGE[row.value.id]) || []),
    containers: computed(() => all.rows.value.filter((c) => c.host === id())),
    services: computed(() => sortServices(services.value.filter((s) => s.hosts.includes(id())))),
    alerts: computed(() => ALERTS.filter((a) => a.host === id() && a.state === 'firing')),
    logSettings: useHostLogs(() => row.value?.host),
    manage: null,
  }
}

export function useContainerPage(hostId, name) {
  const tel = useTelemetry()
  const hosts = useFleet().rows
  const { rows } = useFleetContainers()
  const host = computed(() => hosts.value.find((r) => r.id === hostId())?.host ?? null)
  const c = computed(() => rows.value.find((x) => x.host === hostId() && x.name === name()) ?? null)
  return {
    ...found(c),
    host,
    c,
    points: pagePoints(tel),
    charts: computed(() => containerCharts(c.value, host.value, tel)),
    logs: computed(() => logBars(tel, (x) => x.id === `ctr:${c.value.id}`)),
    /** A failure still going on: { at, tone } */
    incident: computed(() => incidentOf([c.value])),
    events: computed(() => containerEvents(c.value, host.value)),
    act: (kind) => actOn(c.value, kind),
  }
}
