import { computed, reactive, ref, shallowReactive } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { useTelemetry } from '@/composables/useTelemetry'
import { ALERTS } from '@/data/mock'
import { byAmount } from '@/data/amountMock'
import { joined, serviceKey } from '@/data/containerRowsMock'
import { projectById } from '@/data/fleetMock'
import { incidentOf, pagePoints } from '@/data/laneMock'
import { eventsOf, frequentLines, lanesOf, statesOf } from '@/data/serviceDetailMock'
import { hasTraces } from '@/data/tracesMock'
import { CONNECTED, EXTRA_SERVICES, RULES_ON, requestMetrics, rowsByExpr, typedMetrics } from '@/data/servicesMock'
import { isProblem, splitImage } from '@/lib/containerRows'
import { SERVICE_STATE, classify, neighboursOf } from '@/lib/services'
import { SOURCE_STATUS } from '@/lib/sources'
import { TYPES, accessError, accessBody, fillExpr, typeOfImage } from '@/lib/types'
import { sleep } from '@/lib/time'
import { t } from '@/i18n'
import { useFleet, useFleetContainers } from './fleet'
import { clusterOfService, useClusters } from './clusters'
import { addServiceSource, useSources } from './sources'
import { tracesOn } from './traces'

// Services on demo data. Connected, added and linked services live until the page is reloaded

const connected = shallowReactive({ ...CONNECTED })
const added = reactive([])
const chosen = reactive({}) // service → the type a person has chosen: '' means none
const switched = reactive({}) // "project/type/rule" → enabled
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

  const finish = (from) => {
    // The cluster knows how many containers are needed and why there are fewer
    const cluster = from.swarm || from.kubernetes ? clusterOfService(from.id) : null
    const of = cluster?.service
    const s = { ...from, cluster, ...(of?.trouble && { stateKey: of.running ? 'partial' : 'down' }) }
    const source = connected[s.id] ?? s.source ?? null
    const metrics = source || s.told ? 'on' : s.type ? 'off' : 'none'
    const wave = waveOf(s.hosts.length ? s.hosts : hosts.value.slice(0, 1).map((h) => h.id))
    const none = { main: [], charts: [] }
    const own = source && s.type ? typedMetrics(s, wave) : none
    const teller = s.told ?? (s.origin === 'otlp' ? s : null)
    const asked = teller ? requestMetrics(teller, wave) : none
    const here = ALERTS.filter((a) => s.hosts.includes(a.host))
    // An alert about another container on the same host does not concern the service
    const others = containers.value.filter((c) => c.service !== s.name && s.hosts.includes(c.host)).map((c) => c.name)
    const alerts = here.filter((a) => s.origin === 'container' && String(a.value).includes(s.name))
    return {
      ...s,
      source,
      metrics,
      wave,
      main: [...asked.main, ...own.main],
      charts: [...asked.charts, ...own.charts],
      asked: asked.charts,
      own: own.charts,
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
        kubernetes: c.kubernetes,
        joined: !c.swarm && !c.kubernetes && joined.has(serviceKey(c)),
        name: c.service,
        stack: c.compose,
        project: c.project,
        origin: 'container',
        ...classify(c.service, c.compose, splitImage(c.image).repo, id in chosen ? chosen[id] || null : typeOfImage(splitImage(c.image).repo)),
        typeChosen: id in chosen,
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

  // A service without a single container: hosts do not see it, only the cluster reports on it
  const empty = computed(() =>
    useClusters().rows.value.flatMap((c) =>
      c.services.filter((s) => !s.nodes.length && !s.job).map((s) =>
        finish({
          id: s.id, key: s.id, swarm: c.kind === 'swarm', kubernetes: c.kind === 'kubernetes', name: s.name, stack: s.stack, project: c.project, origin: 'container', ...classify(s.name, s.stack, splitImage(s.image).repo),
          containers: [], running: 0, total: s.desired, hosts: [], versions: [splitImage(s.image).tag], stateKey: 'down', reason: '', cpu: null, mem: null, restarts: 0,
        }),
      ),
    ),
  )

  return { rows: computed(() => [...fromContainers.value, ...empty.value, ...rest.value]), hosts }
}

const READY = { ready: computed(() => true), failed: computed(() => '') }

export function useServices() {
  cache ??= build()
  return { ...READY, rows: cache.rows, hosts: cache.hosts, canConnect: () => true }
}

/** The condition that selects the program's series */
const filterOf = (s) => `job="${s.name}",host=~"${s.hosts.join('|')}",project="${s.project.id}"`
/** A program series for a query from its type; null means the query is about something else */
export function typeAnswer(expr) {
  for (const s of useServices().rows.value) {
    if (!s.own.length || !expr.includes(filterOf(s))) continue
    const found = rowsByExpr(s, s.wave).find(([e]) => fillExpr(e, { filter: filterOf(s), window: '$window' }) === expr)
    if (found) return found[1]
  }
  return null
}

/** Connecting a program. To show failures in the demo: port 9999 is no connection, 1111 is the password, 2222 is a missing right */
export function useConnection() {
  let made = null
  return {
    drop: async () => (made = null),
    async check(what, form, signal) {
      await sleep(1100)
      if (signal.aborted) return null
      const [place] = what.places
      const body = accessBody(form, place)
      const { host: address, port } = new URL(body.url.replace(/^\w+:/, 'http:'))
      made = { ...what, type: form.type, host: place.host, address, body }
      const lastCode = { 9999: 'refused', 1111: 'password', 2222: 'grant' }[port]
      return { ok: !lastCode, usable: !lastCode || lastCode === 'grant', text: lastCode ? accessError({ ...body, lastCode }) : '' }
    },
    async done(service) {
      const it = made
      made = null
      if (service) return connect(service, it.body), service.id
      return addProgram(it)
    },
  }
}

/** Ready rules of the type in a project */
export function useTypeRules(type, project) {
  const key = (rule) => `${project()}/${type()}/${rule}`
  const seeded = (rule) => project() === 'prod' && byAmount(RULES_ON, { min: [], empty: [] }).includes(`${type()}/${rule}`)
  return {
    rules: computed(() => (type() ? TYPES[type()].rules.map((r) => ({ key: r.key, severity: r.severity, name: t(`services.rule.${r.key}`), on: switched[key(r.key)] ?? seeded(r.key) })) : null)),
    canSet: computed(() => true),
    async set(keys, on) {
      for (const one of keys) switched[key(one)] = on
    },
  }
}

/** What program this is: postgres, mysql, redis, nginx, none for none of them, auto to tell by the image */
export async function setType(s, type) {
  if (type === 'auto') delete chosen[s.id]
  else chosen[s.id] = type === 'none' ? '' : type
  delete connected[s.id]
}

/** An exporter already collects the program's metrics: it is the source */
export async function linkExporter(source, service) {
  connected[service.id] = source
}

const agentSource = ({ id, name, type, hosts }, project, scrape) => {
  addServiceSource({ id: `agent-${id}`, name, type, project, scrape, via: hosts })
  return `agent-${id}`
}

/** Turn on charts by type */
function connect(s, scrape) {
  connected[s.id] = agentSource(s, s.project.id, scrape)
}

/** A program on a host without a container */
function addProgram({ name, type, host, project, body }) {
  const s = { id: `${project}-host-${name}-${host}`, name, stack: '', project, kind: type === 'nginx' ? 'web' : 'data', type, origin: 'program', host, versions: [], load: { cpu: 3, mem: 420 } }
  added.push(s)
  connected[s.id] = agentSource({ ...s, hosts: [host] }, project, body)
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

  const { rules, canSet, set } = useTypeRules(() => (s.value?.own.length ? s.value.type : null), () => s.value?.project.id ?? null)

  return {
    state: computed(() => (s.value ? 'ready' : 'missing')),
    failed: ref(''),
    renamed: ref(null),
    s,
    /** On how many more hosts there is the same service */
    twins: computed(() => (s.value?.key ? rows.value.filter((x) => x.key === s.value.key && x.id !== s.value.id).length : 0)),
    canJoin: computed(() => auth.allowed('hosts', 'write')),
    canLink: computed(() => auth.allowed('sources', 'write')),
    /** The condition that selects the program's series: for a copy to dashboards */
    filter: computed(() => (s.value?.own.length ? filterOf(s.value) : '')),
    /** Metrics are connected but cannot be read */
    trouble: ref(null),
    /** Data is already coming in, but it is not on the chart yet */
    early: ref(null),
    hosts: computed(() => hosts.value.filter((h) => s.value?.hosts.includes(h.id))),
    /** Who reports about the program besides the agent */
    sources: of((x) =>
      [
        { id: x.source, kind: x.origin === 'otlp' ? 'otlp' : 'typed', service: x.id },
        { id: x.told?.source, kind: 'otlp', service: x.told?.id, cut: true },
      ].flatMap((one) => {
        const found = one.id && src.byId(one.id)
        return found ? [{ ...one, name: found.name, dot: SOURCE_STATUS[found.status].dot }] : []
      }),
    ),
    drawn: computed(() => !!s.value),
    /** Lanes on a shared axis: type indicators, resources, logs */
    lanes: of((x) => lanesOf(x, tel)),
    states: of((x) => statesOf(x, points)),
    incident: of((x) => incidentOf(x.containers), null),
    events: of(eventsOf),
    frequent: of((x) => frequentLines(x, tel)),
    /** Who else is in the same stack */
    neighbours: of((x) => neighboursOf(rows.value, x)),
    /** Filters of this service in "Logs" */
    logQuery: of((x) => ({ name: x.name, project: x.project.id }), {}),
    /** Filters of this service in "Traces"; null — it does not send them */
    traceQuery: of((x) => (tracesOn.value && hasTraces(x.name) ? { service: x.name, project: x.project.id } : null), null),
    rules,
    canRule: canSet,
    setRules: set,
    points,
  }
}
