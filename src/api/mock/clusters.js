import { computed, reactive, ref } from 'vue'
import { useSettings } from '@/composables/useSettings'
import { useTelemetry } from '@/composables/useTelemetry'
import { CLUSTERS, memberOf, workOf } from '@/data/clustersMock'
import { projectById } from '@/data/fleetMock'
import { fine, finePoints, pagePoints } from '@/data/laneMock'
import { byAmount } from '@/data/amountMock'
import { HUB } from '@/data/mock'
import { CLUSTER_STATE, clusterEvent, clusterLanes, kubeCommands, phraseOf, sortNodes, swarmCommand } from '@/lib/clusters'
import { stateParts } from '@/lib/lanes'
import { sleep } from '@/lib/time'
import { t } from '@/i18n'
import { useFleet } from './fleet'

// Clusters on demo data. The shape is the same as in hub/clusters.js

const settings = useSettings()
/** The clusters module is on in the hub */
export const clustersOn = computed(() => settings.state.data.clusters ?? byAmount(true, { empty: false }))
export const clustersCount = computed(() => CLUSTERS.length)

const renamed = reactive({})
function rowOf(c, hosts) {
  const nodes = sortNodes(c.nodes.map((n) => ({ ...n, row: hosts.find((h) => h.id === n.host) ?? null })))
  const state = nodes.some((n) => n.state !== 'ready') || c.services.some((s) => s.trouble) ? 'partial' : 'ok'
  const row = { ...c, name: renamed[c.id] ?? c.name, project: projectById(c.project), nodes, state, ...CLUSTER_STATE[state] }
  return { ...row, phrase: phraseOf(row), troubles: c.services.filter((s) => s.trouble).map((s) => ({ service: s.name, stack: s.stack, serviceId: s.id, stuck: s.stuck, ...s.trouble })) }
}
const rows = computed(() => {
  const hosts = useFleet().rows.value
  return clustersOn.value ? CLUSTERS.map((c) => rowOf(c, hosts)) : []
})

export const useClusters = () => ({ rows, ready: ref(true), failed: ref(''), canAdd: computed(() => true), /** Servers in a cluster nobody reports on */ lost: computed(() => []) })
/** The host's cluster; null — not in a cluster or the module is off */
export const clusterOfHost = (id) => (clustersOn.value ? memberOf(id) : null)
/** What the cluster knows about a service */
export function clusterOfService(id) {
  if (!clustersOn.value) return null
  for (const c of rows.value) {
    const service = c.services.find((s) => s.id === id)
    if (service) return { id: c.id, name: c.name, kind: c.kind, service }
  }
  return null
}

export function useClusterPage(id) {
  const tel = useTelemetry()
  const c = computed(() => rows.value.find((x) => x.id === id()) ?? null)
  const points = pagePoints(tel)
  const times = computed(() => {
    const { n } = finePoints(tel)
    return Array.from({ length: n }, (_, i) => points.timeAt(i))
  })
  const load = (key) => c.value.nodes.filter((n) => n.host).map((n) => ({ name: n.name, values: fine(tel.state.series[n.host]?.[key] ?? [], `${n.host}${key}`) }))
  return {
    state: computed(() => (c.value ? 'ready' : 'missing')), failed: ref(''), c, points,
    groups: computed(() => clusterLanes({ ...workOf(c.value, times.value), cpu: load('cpu'), mem: load('mem') }, c.value.kind)),
    volumes: computed(() => c.value.volumes),
    states: computed(() => c.value.nodes.map((n) => ({ id: n.id, name: n.name, to: `/hosts/${n.host}`, label: n.state, parts: stateParts(times.value.map(() => (n.state === 'ready' ? 1 : null)), points, null) }))),
    events: computed(() => c.value.events.map((e, i) => clusterEvent(e, i, c.value.kind))),
    canChange: computed(() => true),
    rename: async (name) => void (renamed[c.value.id] = name),
    forget: null, // only a cluster that has been silent for a long time can be removed
  }
}

/** Connecting: a key and a command. The demo waits for nothing */
export function useClusterConnect() {
  return {
    projects: computed(() => ['edge', 'prod', 'stage'].map((p) => ({ value: p, label: projectById(p)?.name ?? p }))),
    found: computed(() => null),
    async command({ kind, cluster, place }) {
      await sleep(500)
      const about = { url: HUB.url, token: 'kz_ing_demo…', image: HUB.agentImage }
      return kind === 'swarm' ? [{ value: 'docker', label: 'Docker', code: swarmCommand(about) }] : kubeCommands({ ...about, image: 'docker.io/mihashiradev/kazami-agent:0.4.2', chart: HUB.agentChart, chartVersion: HUB.chartVersion, manifest: HUB.agentManifest, cluster, place })
    },
    note: t('clusters.connect.demo'),
  }
}
