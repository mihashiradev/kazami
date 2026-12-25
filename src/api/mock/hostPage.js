import { computed } from 'vue'
import { actOn, useFleet, useFleetContainers } from './fleet'
import { useServices } from './services'
import { ALERTS } from '@/data/mock'
import { useTelemetry } from '@/composables/useTelemetry'
import { containerSeries } from '@/lib/containers'
import { hostSections } from '@/lib/hostDetail'
import { sortServices } from '@/lib/services'
import { STORAGE } from '@/data/hardwareMock'

// Host and container pages on demo data. The shape is the same as in hub/hostPage.js

/** Time of the chart points: labels, the selected window and a link to the logs for it */
function usePoints() {
  const tel = useTelemetry()
  return {
    axis: computed(() => tel.axisLabels.value),
    tips: computed(() => tel.labels.value),
    timeAt: tel.timeAt,
    period: computed(() => tel.state.period),
    zoom: null,
    logs: true,
    live: computed(() => tel.state.autoRefresh),
  }
}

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
    points: usePoints(),
    sections: computed(() => hostSections(row.value.host, tel.state.series[row.value.id])),
    storage: computed(() => (row.value?.host.online && STORAGE[row.value.id]) || []),
    containers: computed(() => all.rows.value.filter((c) => c.host === id())),
    services: computed(() => sortServices(services.value.filter((s) => s.hosts.includes(id())))),
    alerts: computed(() => ALERTS.filter((a) => a.host === id() && a.state === 'firing')),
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
    points: usePoints(),
    charts: computed(() => containerSeries(c.value, host.value, tel.state.series[host.value.id], tel.period.value)),
    events: null,
    act: (kind) => actOn(c.value, kind),
  }
}
