import { computed, defineAsyncComponent, reactive, ref, shallowReactive } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { useTelemetry } from '@/composables/useTelemetry'
import { ALERTS } from '@/data/mock'
import { joined, serviceKey } from '@/data/containerRowsMock'
import { projectById } from '@/data/fleetMock'
import { incidentOf, pagePoints } from '@/data/laneMock'
import { eventsOf, frequentLines, lanesOf, statesOf } from '@/data/serviceDetailMock'
import { CONNECTED, EXTRA_SERVICES, rulesOf, typedMetrics } from '@/data/servicesMock'
import { isProblem, splitImage } from '@/lib/containerRows'
import { SERVICE_STATE, TYPES, classify, neighboursOf, typeLabel } from '@/lib/services'
import { SOURCE_STATUS } from '@/lib/sources'
import { sleep } from '@/lib/time'
import { t } from '@/i18n'
import { useFleet, useFleetContainers } from './fleet'
import { addServiceSource, useSources } from './sources'

// Services on demo data. Connected, added and linked services live until the page is reloaded

/** Wizard for connecting metrics by program type */
export const ConnectModal = defineAsyncComponent(() => import('@/components/services/ConnectModal.vue'))

const connected = shallowReactive({ ...CONNECTED })
const added = reactive([])
const switched = reactive({}) // "service/rule" → enabled
const linked = reactive({}) // a program that sends data itself → the service in whose containers it runs

/** State by containers: a silent host is the host's trouble, not the service's; a program failing healthcheck is still alive */
function stateOf(list) {
  const live = list.filter((c) => c.stateKey !== 'silent' && c.stateKey !== 'stopped')
  if (!live.length) return list.some((c) => c.stateKey === 'silent') ? 'silent' : 'stopped'
  const bad = live.filter(isProblem).length
  return !bad ? 'ok' : bad === live.length && !live.some((c) => c.stateKey === 'unhealthy') ? 'down' : 'partial'
}

const sum = (list, key) => (list.some((x) => x[key] != null) ? list.reduce((n, x) => n + (x[key] ?? 0), 0) : null)

let cache = null
function build() {
  const tel = useTelemetry()
  const { rows: containers } = useFleetContainers()
  const { rows: hosts } = useFleet()

  /** Host load relative to the usual: all service charts "breathe" with it */
  const waveOf = (ids) => {
    const online = hosts.value.filter((h) => ids.includes(h.id) && h.host.online)
    const n = tel.period.value.points
    return Array.from({ length: n }, (_, i) => (online.length ? online.reduce((a, h) => a + (tel.state.series[h.id].cpu[i] ?? 0) / h.host.base.cpu, 0) / online.length : null))
  }

  const finish = (s) => {
    const source = connected[s.id] ?? s.source ?? null
    const metrics = source || s.told ? 'on' : s.type ? 'off' : 'none'
    const wave = waveOf(s.hosts.length ? s.hosts : hosts.value.slice(0, 1).map((h) => h.id))
    const typed = source ? typedMetrics(s, wave) : { main: [], charts: [] }
    if (s.told) {
      const own = typedMetrics({ ...s.told, origin: 'otlp' }, wave)
      typed.main = [...own.main, ...typed.main]
      typed.charts = [...own.charts, ...typed.charts]
    }
    const here = ALERTS.filter((a) => s.hosts.includes(a.host))
    // An alert about another container on the same host does not concern the service
    const others = containers.value.filter((c) => c.service !== s.name && s.hosts.includes(c.host)).map((c) => c.name)
    const alerts = here.filter((a) => s.origin === 'container' && String(a.value).includes(s.name))
    return {
      ...s,
      source,
      metrics,
      wave,
      ...typed,
      ...SERVICE_STATE[s.stateKey],
      alerts,
      hostAlerts: here.filter((a) => a.state === 'firing' && !alerts.includes(a) && !others.some((name) => String(a.value).includes(name))),
    }
  }

  const fromContainers = computed(() => {
    const map = new Map()
    for (const c of containers.value) map.set(c.serviceId, [...(map.get(c.serviceId) ?? []), c])
    return [...map].map(([id, list]) => {
      const c = list[0]
      return finish({
        id,
        told: EXTRA_SERVICES.find((x) => linked[x.id] === id),
        key: serviceKey(c),
        swarm: c.swarm,
        joined: !c.swarm && joined.has(serviceKey(c)),
        name: c.service,
        stack: c.compose,
        project: c.project,
        origin: 'container',
        ...classify(c.service, c.compose, splitImage(c.image).repo),
        containers: list,
        running: list.filter((x) => x.stateKey === 'ok').length,
        total: list.filter((x) => x.stateKey !== 'stopped').length || list.length,
        hosts: [...new Set(list.map((x) => x.host))],
        versions: [...new Set(list.map((x) => x.tag))],
        stateKey: stateOf(list),
        reason: list.find(isProblem)?.reason ?? '',
        cpu: sum(list, 'cpuNow'),
        mem: sum(list, 'memNow'),
        restarts: list.reduce((n, x) => n + x.restarts, 0),
      })
    })
  })

  const rest = computed(() =>
    [...EXTRA_SERVICES, ...added].filter((s) => !fromContainers.value.some((x) => x.told?.id === s.id)).map((s) => {
      const host = s.host && hosts.value.find((h) => h.id === s.host)
      const n = s.instances?.length ?? 1
      return finish({
        ...s,
        project: projectById(s.project),
        containers: [],
        running: n,
        total: n,
        hosts: s.host ? [s.host] : [],
        stateKey: host && !host.host.online ? 'silent' : s.load.partial ? 'partial' : 'ok',
        cpu: s.load.cpu,
        mem: s.load.mem,
        restarts: null,
      })
    }),
  )

  return { rows: computed(() => [...fromContainers.value, ...rest.value]), hosts }
}

const READY = { ready: computed(() => true), failed: computed(() => '') }

export function useServices() {
  cache ??= build()
  return { ...READY, rows: cache.rows, hosts: cache.hosts }
}

/** Access check. To show failures in the demo: port 9999 is no connection, 1111 is the password, 2222 is a missing right */
export async function checkAccess(type, address) {
  await sleep(1100)
  const port = address.trim().split(':').at(-1)
  const error = { 9999: 'connect', 1111: 'password', 2222: 'grant' }[port]
  return error ? { ok: false, text: t(`services.connect.error.${error}`, { address, type: TYPES[type].label }) } : { ok: true }
}

const agentSource = ({ id, name, type, hosts }, project, address) => {
  addServiceSource({ id: `agent-${id}`, name, type, project, address, via: hosts })
  return `agent-${id}`
}

/** Turn on charts by type */
export function connect(s, address) {
  connected[s.id] = agentSource(s, s.project.id, address)
}

/** A program on a host without a container */
export function addProgram({ name, type, host, address }) {
  cache ??= build()
  const project = cache.hosts.value.find((h) => h.id === host).project.id
  const s = { id: `${project}-host-${name}-${host}`, name, stack: '', project, kind: type === 'nginx' ? 'web' : 'data', type, origin: 'program', host, versions: [], load: { cpu: 3, mem: 420 } }
  added.push(s)
  connected[s.id] = agentSource({ ...s, hosts: [host] }, project, address)
  return s.id
}

/** The same services on different hosts are one program. Returns the id of the shared service */
export async function join(s) {
  const from = cache.rows.value.find((x) => x.key === s.key && x.source)?.source
  if (from) connected[s.key] = from
  joined.add(s.key)
  return s.key
}

/** Back to one service per host. Returns the id of the first of them */
export async function split(s) {
  if (s.source) for (const host of s.hosts) connected[`${s.key}-${host}`] = s.source
  joined.delete(s.key)
  return `${s.key}-${s.hosts[0]}`
}

/** A program that sends data itself runs in the containers of service id. Returns its id */
export async function link(s, id) {
  for (const [from, to] of Object.entries(linked)) if (to === id) delete linked[from]
  linked[s.id] = id
  return id
}

/** The source's data no longer belongs to this service */
export async function unlink(source) {
  delete linked[source.service]
}

export function useServicePage(id) {
  const tel = useTelemetry()
  const auth = useAuth()
  const { rows, hosts } = useServices()
  const src = useSources()
  const s = computed(() => rows.value.find((x) => x.id === id()) ?? null)

  const of = (get, empty = []) => computed(() => (s.value ? get(s.value) : empty))
  const points = pagePoints(tel)

  const rules = computed(() => (s.value ? rulesOf(s.value).map((r) => ({ ...r, on: switched[`${s.value.id}/${r.key}`] ?? r.on })) : []))

  return {
    state: computed(() => (s.value ? 'ready' : 'missing')),
    failed: ref(''),
    renamed: ref(null),
    s,
    /** On how many more hosts there is the same service */
    twins: computed(() => (s.value?.key ? rows.value.filter((x) => x.key === s.value.key && x.id !== s.value.id).length : 0)),
    canJoin: computed(() => auth.allowed('hosts', 'write')),
    canLink: computed(() => auth.allowed('sources', 'write')),
    hosts: computed(() => hosts.value.filter((h) => s.value?.hosts.includes(h.id))),
    /** Who reports about the program besides the agent */
    sources: of((x) =>
      [
        { id: x.source, kind: x.origin === 'otlp' ? 'otlp' : 'typed', service: x.id },
        { id: x.told?.source, kind: 'otlp', service: x.told?.id },
      ].flatMap((one) => {
        const found = one.id && src.byId(one.id)
        return found ? [{ ...one, name: found.name, dot: SOURCE_STATUS[found.status].dot }] : []
      }),
    ),
    drawn: computed(() => !!s.value),
    /** Lanes on a shared axis: type indicators, resources, logs */
    lanes: of((x) => lanesOf(x, tel, TYPES[x.type] && !x.told ? t('services.page.typed', { type: typeLabel(x) }) : t('services.page.requests'))),
    states: of((x) => statesOf(x, points)),
    incident: of((x) => incidentOf(x.containers), null),
    events: of(eventsOf),
    frequent: of((x) => frequentLines(x, tel)),
    /** Who else is in the same stack */
    neighbours: of((x) => neighboursOf(rows.value, x)),
    /** Filters of this service in "Logs" */
    logQuery: of((x) => ({ name: x.name, project: x.project.id }), {}),
    rules,
    setRule: (key, on) => (switched[`${s.value.id}/${key}`] = on),
    points,
  }
}
