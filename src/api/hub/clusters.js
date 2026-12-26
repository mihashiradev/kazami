// @ts-check
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import { api } from '../client'
import { mayAnywhere, mayIn } from './alertList'
import { useAuth } from './auth'
import { timesOf } from './charts'
import { hostList, hostRowOf, hosts, projectOf } from './fleet'
import { INSTANCE } from './instance'
import { useList } from './list'
import { useMetrics } from './metrics'
import { usePage, usePoints } from './page'
import { useProjects } from './projects'
import { useTimeRange } from '@/composables/useTimeRange'
import { CLUSTER_STATE, clusterEvent, clusterLanes, phraseOf, kubeCommands, sortNodes, swarmCommand } from '@/lib/clusters'
import { stateParts } from '@/lib/lanes'
import { t } from '@/i18n'

// Clusters: the agent on a manager server reports them, and the load comes from the hosts' own metrics
const auth = useAuth()
const metrics = useMetrics()
const { projects } = useProjects()
const { range } = useTimeRange()
const org = () => auth.org.value?.slug ?? ''
const at = (id) => ({ org: org(), id })
const GB = 1024 ** 3
const MIN = 60_000

/** The clusters module is on in the hub */
export const clustersOn = computed(() => !!auth.org.value?.clusters)

const EMPTY = { items: /** @type {any[]} */ ([]), lost: /** @type {string[]} */ ([]) }
const lost = shallowRef(/** @type {string[]} */ ([]))
const clusterList = useList(['clusters', 'hosts'], async (slug) => {
  const answer = clustersOn.value && mayAnywhere('hosts', 'read') ? await api('get', '/orgs/{org}/clusters', { params: { org: slug } }) : EMPTY
  lost.value = answer.lost
  return answer.items
})
watch(clustersOn, () => clusterList.read())

function rowOf(c, byName) {
  const since = (v) => (v ? Math.max(0, Math.round((Date.now() - Date.parse(v)) / MIN)) : null)
  const nodes = sortNodes(c.nodes.map((n) => ({ ...n, memGb: Math.round((n.memoryBytes / GB) * 10) / 10, row: byName.get(n.host) ?? null })))
  const kube = c.kind === 'kubernetes'
  const services = c.services.map((s) => ({ ...s, trouble: s.trouble && { ...s.trouble, sinceMin: since(s.trouble.since) } }))
  const row = { ...c, nodes, services, project: c.project ? projectOf(c.project) : null, reportedAt: Date.parse(c.reportedAt), ...CLUSTER_STATE[c.state] }
  return {
    ...row, phrase: phraseOf(row),
    troubles: services.filter((s) => s.trouble).map((s) => ({ service: s.name, stack: s.stack, serviceId: s.id, stuck: s.stuck, ...s.trouble })),
    volumes: kube ? c.volumes.map((v) => ({ ...v, sizeGb: v.capacityBytes / GB, used: null })) : services.flatMap((s) => s.volumes.map((name) => ({ name, service: s.name, serviceId: s.id, nodes: s.nodes }))),
  }
}
const rows = computed(() => {
  const byName = new Map(hosts.value.map((h) => [h.name, hostRowOf(h)]))
  return clusterList.items.value.map((c) => rowOf(c, byName))
})
export const clustersCount = computed(() => rows.value.length)

export function useClusters() {
  clusterList.use()
  hostList.use()
  return { rows, lost, ready: clusterList.ready, failed: clusterList.failed, canAdd: computed(() => mayAnywhere('sources', 'write')) }
}

const members = computed(() => new Map(rows.value.flatMap((c) => c.nodes.filter((n) => n.host).map((node) => [node.host, { id: c.id, name: c.name, kind: c.kind, node }]))))
/** The host's cluster; null — not in a cluster or the module is off */
export const clusterOfHost = (id) => members.value.get(id) ?? null
const ofServices = computed(() => new Map(rows.value.flatMap((c) => c.services.map((service) => [service.id, { id: c.id, name: c.name, kind: c.kind, service }]))))
/** What the cluster knows about a service */
export const clusterOfService = (id) => ofServices.value.get(id) ?? null

const NONE = { times: /** @type {number[]} */ ([]), running: null, desired: null, ready: {}, cpu: [], mem: [], full: {} }
/** Cluster series for the selected period */
function useSeries(cluster) {
  const data = shallowRef(/** @type {any} */ (NONE))
  /** @type {AbortController | null} */
  let abort = null
  async function load() {
    const c = cluster()
    abort?.abort()
    if (!c) return void (data.value = NONE)
    const { signal } = (abort = new AbortController())
    const when = range.value
    const who = `{cluster=${JSON.stringify(c.name)}}`
    const on = `{host=~${JSON.stringify(c.nodes.filter((n) => n.host).map((n) => n.host.replace(/[\\^$.*+?()[\]{}|]/g, '\\$&')).join('|') || '-')}}`
    const read = (expr) => metrics.run(expr, when, signal).then((r) => r.series, () => []) // one chart may be missing, the others are needed
    const disks = c.kind === 'kubernetes' && c.volumes.length > 0
    const volume = (what) => (disks ? read(`max by (namespace, volume) (cluster_volume_${what}_bytes${who})`) : [])
    const [running, desired, ready, cpu, mem, used, size] = await Promise.all([
      read(`sum(cluster_service_replicas_running${who})`), read(`sum(cluster_service_replicas_desired${who})`), read(`max by (node) (cluster_node_ready${who})`),
      read(`max by (host) (host_cpu_usage_percent${on})`), read(`max by (host) (host_memory_usage_percent${on})`), volume('used'), volume('capacity'),
    ])
    if (signal.aborted) return
    const last = (series) => Object.fromEntries(series.map((s) => [`${s.labels.namespace}/${s.labels.volume}`, s.values.findLast((v) => v != null)]))
    const [taken, whole] = [last(used), last(size)]
    const named = (series) => series.map((s) => ({ name: s.labels.host, values: s.values }))
    data.value = { times: timesOf(when), running: running[0]?.values ?? null, desired: desired[0]?.values ?? null, ready: Object.fromEntries(ready.map((s) => [s.labels.node, s.values])), cpu: named(cpu), mem: named(mem), full: Object.fromEntries(Object.keys(taken).filter((k) => whole[k]).map((k) => [k, { used: (taken[k] / whole[k]) * 100, sizeGb: whole[k] / GB }])) }
  }
  watch([() => cluster()?.id, () => cluster()?.name, () => cluster()?.nodes.length, () => range.value.id], load, { immediate: true })
  onScopeDispose(() => abort?.abort())
  return data
}

export function useClusterPage(id) {
  const list = useClusters()
  const c = computed(() => rows.value.find((x) => x.id === id()) ?? null)
  const page = usePage(id, ['clusters'], async () => (await api('get', '/orgs/{org}/clusters/{id}/events', { params: at(id()) })).items)
  const data = useSeries(() => c.value)
  const points = usePoints(data)
  const canChange = computed(() => !!c.value && mayIn('hosts', c.value.project?.id ?? null, 'write'))
  return {
    state: computed(() => (c.value ? 'ready' : list.ready.value ? 'missing' : 'loading')),
    failed: computed(() => list.failed.value || page.failed.value), c, points, canChange,
    groups: computed(() => clusterLanes(data.value, c.value?.kind)),
    /** The volume is as full as the node says: it may be larger than requested */
    volumes: computed(() => (c.value?.volumes ?? []).map((v) => ({ ...v, ...data.value.full[`${v.stack}/${v.name}`] }))),
    states: computed(() => c.value.nodes.map((n) => ({ id: n.id, name: n.name, to: n.host ? `/hosts/${n.host}` : { query: { tab: 'nodes' } }, label: n.state, parts: stateParts((data.value.ready[n.name] ?? []).map((v) => (v ? 1 : null)), points, null) })).filter((s) => s.parts.length)),
    events: computed(() => (page.data.value ?? []).map((e, i) => clusterEvent(e, i, c.value?.kind))),
    async rename(name) {
      await api('patch', '/orgs/{org}/clusters/{id}', { params: at(id()), body: { name } })
      await clusterList.read()
    },
    /** Only something long silent can be removed: a live cluster would reappear at once */
    forget: computed(() => (c.value?.state === 'silent' && canChange.value ? async () => {
      await api('delete', '/orgs/{org}/clusters/{id}', { params: at(id()) })
      await clusterList.read()
    } : null)),
  }
}

/** Connecting: a key for agents, one command and waiting for the new cluster */
export function useClusterConnect() {
  const before = shallowRef(/** @type {string[] | null} */ (null))
  clusterList.use()
  const timer = setInterval(() => before.value && clusterList.read(), 5000)
  onScopeDispose(() => clearInterval(timer))
  return {
    note: '',
    projects: computed(() => [...projects.value.filter((p) => mayIn('sources', p.id, 'write')).map((p) => ({ value: p.id, label: p.name })), ...(mayIn('sources', null, 'write') ? [{ value: '', label: t('sources.tokens.noProject') }] : [])]),
    /** A cluster that was not there before the command */
    found: computed(() => (before.value && rows.value.find((c) => !before.value?.includes(c.id))?.id) || null),
    /** Commands to choose from: { value, label, code } */
    async command({ kind, project, cluster, place }) {
      const key = await api('post', '/orgs/{org}/ingest-keys', { params: { org: org() }, body: { kind: 'agent', name: cluster || kind, project: project || null } })
      before.value = rows.value.map((c) => c.id)
      const { agentImage: image, agentChart: chart, chartVersion, agentManifest: manifest, pin } = INSTANCE.endpoints
      const about = { url: INSTANCE.publicUrl, pin, token: key.token, image }
      return kind === 'swarm' ? [{ value: 'docker', label: 'Docker', code: swarmCommand(about) }] : kubeCommands({ ...about, chart, chartVersion, manifest, cluster, place })
    },
  }
}
