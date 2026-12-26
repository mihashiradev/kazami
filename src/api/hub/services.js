// @ts-check
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import { api } from '../client'
import { alertList, firing, mayIn } from './alertList'
import { useAuth } from './auth'
import { countLines, usePresetCharts } from './charts'
import { containerList, containerRows, hostList, may, useFleet, useFleetContainers } from './fleet'
import { CONTAINER_PRESETS, containerCharts, eventOf, incidentOf } from './hostPage'
import { lineOf } from './logs'
import { MB, prevOf, seriesOf, usePage, usePoints } from './page'
import { boxesOf, serviceList, serviceRowOf, serviceRows, useServiceRows } from './serviceList'
import { sourceList } from './sourceList'
import { useTimeRange } from '@/composables/useTimeRange'
import { valueText } from '@/lib/alerting'
import { add, containerLanes, logsLane, stackOf, stateParts } from '@/lib/lanes'
import { foldLines } from '@/lib/logLines'
import { REQUEST_LEVELS, neighboursOf } from '@/lib/services'
import { SOURCE_STATUS } from '@/lib/sources'
import { t } from '@/i18n'

// Hub services. The hub itself knows which containers are one program; here they are only shown
const auth = useAuth()
const { range } = useTimeRange()
const org = () => auth.org.value?.slug ?? ''

/** Wizard for connecting metrics by program type: the hub cannot do this yet, and there are no buttons to it */
export const ConnectModal = null

export function useServices() {
  useServiceRows()
  const { rows: hosts } = useFleet()
  return { ready: computed(() => serviceList.ready.value && containerList.ready.value), failed: serviceList.failed, rows: serviceRows, hosts }
}

const change = async (s, joined) => {
  const { id } = await api('patch', '/orgs/{org}/services/{id}', { params: { org: org(), id: s.id }, body: { joined } })
  serviceList.read()
  return id
}
/** The same services on different hosts are one program. Returns the id of the shared service */
export const join = (s) => change(s, true)
/** Back to one service per host. Returns the id of the first of them */
export const split = (s) => change(s, false)

const attach = (source, service) => api('put', '/orgs/{org}/sources/{id}/service', { params: { org: org(), id: source }, body: { service } })
/** A program that sends data itself runs in the containers of service id. Returns its id */
export async function link(s, id) {
  for (const x of s.sources) if (x.kind === 'otlp') await attach(x.id, id)
  serviceList.read()
  return id
}
/** The source's data no longer belongs to this service */
export async function unlink(source) {
  await attach(source.id, '')
  serviceList.read()
}

// ——— Charts ———

const REQUEST_PRESETS = ['svc_codes', 'svc_errors', 'svc_latency', 'svc_cpu', 'svc_mem']
const CODE_COLORS = { '4xx': 'var(--status-warn)', '5xx': 'var(--status-crit)', '3xx': 'var(--series-4)', '2xx': 'var(--series-1)' }
const alive = (lane) => lane.series.some((s) => s.values.some((v) => v != null))

/** Requests, errors and response time — from OpenTelemetry HTTP metrics */
function requestLanes({ byId: p, before }) {
  const codes = seriesOf(p.svc_codes, { order: ['1xx', '2xx', '3xx', '4xx', '5xx'] })
  return [
    { id: 'svc-codes', of: 'rps', title: t('services.m.requestsByCode'), unit: t('services.unit.perSec'), decimals: 1, kind: 'bars', stacked: true, colors: codes.map((s) => CODE_COLORS[s.name] ?? 'var(--neutral)'), prev: prevOf(before.svc_codes), series: codes },
    { id: 'svc-errors', of: 'err', title: t('services.m.errors'), unit: '%', decimals: 1, levelOf: REQUEST_LEVELS.err, series: seriesOf(p.svc_errors, { name: () => '5xx' }) },
    { id: 'svc-latency', of: 'p95', title: t('services.m.latency'), unit: t('services.unit.ms'), decimals: 0, levelOf: REQUEST_LEVELS.p95, prev: prevOf(before.svc_latency, { scale: 0.001, key: 'p95' }), series: seriesOf(p.svc_latency, { scale: 0.001, order: ['p95', 'p50'] }) },
  ].filter(alive)
}

const cpuLane = { id: 'cpu', title: 'CPU', unit: '%', decimals: 1, stacked: true }
const memLane = { id: 'mem', title: t('hosts.chart.memory'), unit: t('hosts.unit.mb'), decimals: 0, bytes: true, stacked: true }
/** What a program without a container says about itself */
const ownLanes = ({ byId: p, before }) =>
  [
    { ...cpuLane, sub: t('services.page.oneCore'), prev: prevOf(before.svc_cpu), series: stackOf(seriesOf(p.svc_cpu)) },
    { ...memLane, prev: prevOf(before.svc_mem, { scale: MB }), series: stackOf(seriesOf(p.svc_mem, { scale: MB })) },
  ].filter(alive)

/** What tells the service's containers apart: the host, or the name if there are several on it */
const nameIn = (s) => (c) => (s.hosts.length < 2 ? c.name : s.containers.filter((x) => x.host === c.host).length < 2 ? c.host : `${c.host} · ${c.name}`)

/** CPU and memory — each container's share stacked on each other, network and disk — all together */
function boxLanes(s, data, cores) {
  const { byId: p, before } = data
  if (s.containers.length === 1) {
    const c = s.containers[0]
    return containerLanes(containerCharts(c, data), c, cores)
  }
  const stack = (rows = {}, scale = 1) => stackOf(s.containers.filter((c) => rows[c.id]).map((c) => ({ name: nameIn(s)(c), values: seriesOf({ x: rows[c.id] }, { scale })[0].values })))
  return [
    { ...cpuLane, prev: prevOf(before.ctr_cpu), series: stack(p.ctr_cpu) },
    { ...memLane, prev: prevOf(before.ctr_mem, { scale: MB }), series: stack(p.ctr_mem, MB) },
    ...containerCharts({}, { byId: { ctr_traffic: p.ctr_traffic, ctr_disk_io: p.ctr_disk_io }, before: {} }).map((x) => ({ ...x, kind: 'mirror' })),
  ].filter(alive)
}

// ——— Logs ———

const LINES = 1000 // this many latest lines are grouped by meaning
/**
 * Service logs: a lane and frequent errors.
 * @param {() => Record<string, string[]>[]} places where to search, in order: the first place that has lines is taken
 */
function useServiceLogs(places) {
  const data = shallowRef(/** @type {{ bars: number[][] | null, frequent: any[] | null, where: Record<string, string[]> | null }} */ ({ bars: null, frequent: null, where: null }))
  /** @type {AbortController | null} */
  let abort = null
  async function load() {
    const list = places()
    abort?.abort()
    const { signal } = (abort = new AbortController())
    const { from, to } = range.value
    try {
      for (const where of list) {
        const bars = await countLines(where, { from, to }, signal)
        if (!bars) continue
        const { lines } = await api('post', '/orgs/{org}/logs/search', {
          params: { org: org() }, body: { ...where, level: ['error', 'warn'], from: new Date(from).toISOString(), to: new Date(to).toISOString(), limit: LINES }, signal,
        })
        if (!signal.aborted) data.value = { bars, frequent: foldLines(lines.map(lineOf)), where }
        return
      }
    } catch {
      // logs may be hidden from the person: then the page simply has none
    }
    if (!signal.aborted) data.value = { bars: null, frequent: null, where: null }
  }
  watch([() => JSON.stringify(places()), () => range.value.id], load, { immediate: true })
  onScopeDispose(() => abort?.abort())
  return data
}

// ——— Page ———

/** An alert about the service itself: by the labels of the container, service or the job of its metrics */
function isAbout(s, { labels: l, project }) {
  if (s.containers.some((c) => c.host === l.host && c.name === l.container)) return true
  if ((project ?? null) !== s.project.id || l.container) return false
  if (s.sources.some((x) => x.job === l.job)) return true
  return l.service === s.name && (l.compose ?? s.stack) === s.stack && (!l.host || !s.hosts.length || s.hosts.includes(l.host))
}
const alertRow = (a) => ({
  id: a.id, name: a.name, severity: a.severity, value: valueText(a.value, a.unit), host: a.labels.host, at: Date.parse(a.firedAt ?? a.since),
  sinceMin: Math.max(0, Math.round((Date.now() - Date.parse(a.firedAt ?? a.since)) / 60_000)),
})

export function useServicePage(id) {
  alertList.use()
  sourceList.use()
  useServiceRows()
  const { rows: fleet } = useFleet()
  useFleetContainers()

  const page = usePage(id, ['hosts', 'containers', 'sources'], async () => {
    const params = { org: org(), id: id() }
    const [service, events] = await Promise.all([
      api('get', '/orgs/{org}/services/{id}', { params }),
      api('get', '/orgs/{org}/services/{id}/events', { params }),
    ])
    return { service, events: events.items }
  })
  const row = computed(() => page.data.value && serviceRowOf(page.data.value.service, boxesOf(containerRows.value)))
  const eventsOf = (c) => page.data.value.events.filter((e) => e.host === c.host && e.container === c.name)

  const jobs = computed(() => [...new Set((row.value?.sources ?? []).filter((x) => x.kind === 'otlp').map((x) => x.job))])
  const { data: boxes, failed: boxesFailed } = usePresetCharts(
    () => (row.value?.containers.length ? { host: row.value.hosts, container: [...new Set(row.value.containers.map((c) => c.name))] } : null),
    CONTAINER_PRESETS, ['ctr_cpu', 'ctr_mem'],
    { key: (l, legend) => {
      if (legend !== 'container') return l[legend]
      const box = row.value?.containers.find((c) => c.host === l.host && c.name === l.container)
      return box ? (row.value.containers.length > 1 ? box.id : l.container) : null
    } },
  )
  const { data: requests, failed: requestsFailed } = usePresetCharts(
    () => (jobs.value.length ? { job: jobs.value, project: row.value.project.id ?? '' } : null),
    REQUEST_PRESETS, ['svc_codes', 'svc_latency', 'svc_cpu', 'svc_mem'], { minWindow: 300 }, // programs send metrics once a minute
  )
  const logs = useServiceLogs(() => {
    const s = row.value
    if (!s) return []
    const names = [...new Set(s.sources.map((x) => x.service).filter(Boolean))]
    return [
      ...(s.containers.length ? [{ type: ['container'], host: s.hosts, name: s.containers.map((c) => c.name) }] : []),
      ...(names.length ? [{ type: ['service'], name: names, ...(s.project.id && { project: [s.project.id] }) }] : []),
    ]
  })

  const points = usePoints(computed(() => (boxes.value.times.length ? boxes.value : requests.value)))
  const about = computed(() => (row.value ? firing.value.filter((a) => isAbout(row.value, a)) : []))
  const typed = computed(() => requestLanes(requests.value))
  const s = computed(() => row.value && {
    ...row.value,
    charts: typed.value,
    alerts: about.value.map(alertRow),
    hostAlerts: firing.value.filter((a) => !about.value.includes(a) && row.value.hosts.includes(a.labels.host) && !a.labels.container && !a.labels.service).map(alertRow),
  })

  return {
    state: computed(() => (page.state.value === 'ready' && !(containerList.ready.value && hostList.ready.value) ? 'loading' : page.state.value)),
    failed: computed(() => page.failed.value || boxesFailed.value || requestsFailed.value),
    /** The service was opened by an address from before a merge — here is the new one */
    renamed: computed(() => (row.value && row.value.id !== id() ? row.value.id : null)),
    s,
    /** On how many more hosts there is the same service */
    twins: computed(() => row.value?.twins ?? 0),
    canJoin: computed(() => !!row.value && may(row.value.project.id, 'write')),
    canLink: computed(() => !!row.value && mayIn('sources', row.value.project.id, 'write')),
    hosts: computed(() => fleet.value.filter((h) => row.value?.hosts.includes(h.id))),
    /** Who reports about the program besides the agent */
    sources: computed(() => (row.value?.sources ?? []).map((x) => {
      const state = sourceList.items.value.find((y) => y.id === x.id)?.state
      return { ...x, dot: state ? SOURCE_STATUS[state].dot : 'off' }
    })),
    /** The charts have been asked for: an empty page really means no data */
    drawn: computed(() => !!row.value && (!row.value.containers.length || boxes.value.times.length > 0) && (!jobs.value.length || requests.value.times.length > 0)),
    /** Lanes on a shared axis: requests, resources, logs */
    lanes: computed(() => {
      const x = row.value
      if (!x) return []
      const resources = x.containers.length ? boxLanes(x, boxes.value, fleet.value.find((h) => h.id === x.hosts[0])?.host.cores) : ownLanes(requests.value)
      const stacked = !!resources[0]?.stacked
      return [
        { key: 'typed', title: t('services.page.requests'), lanes: typed.value },
        {
          key: 'resources', title: t('services.page.resources'),
          note: x.total > 1 ? t(x.origin === 'otlp' ? 'services.page.sumInstances' : 'services.page.sumContainers') : '',
          legend: stacked && resources[0].series.length > 1 ? resources[0].series.map((r) => r.name) : [],
          lanes: resources,
        },
        { key: 'logs', lanes: logs.value.bars ? [logsLane(logs.value.bars)] : [] },
      ].filter((g) => g.lanes.length)
    }),
    states: computed(() => {
      const x = row.value
      const { times, byId } = boxes.value
      if (!x || !times.length) return []
      return x.containers.map((c) => {
        const key = x.containers.length > 1 ? c.id : c.name
        const seen = [byId.ctr_cpu?.[key], byId.ctr_mem?.[key]].filter(Boolean)
        return {
          id: c.id, name: nameIn(x)(c), to: `/hosts/${encodeURIComponent(c.host)}/containers/${encodeURIComponent(c.name)}`, label: c.state.label,
          parts: stateParts(seen.length ? add(seen) : times.map(() => null), points, incidentOf(c, eventsOf(c))),
        }
      })
    }),
    /** A failure still going on: with several containers, the earliest one */
    incident: computed(() => {
      const all = (row.value?.containers ?? []).map((c) => incidentOf(c, eventsOf(c))).filter(Boolean)
      return all.length ? { at: Math.min(...all.map((x) => x.at)), tone: all.some((x) => x.tone === 'crit') ? 'crit' : 'warn' } : null
    }),
    events: computed(() => {
      if (!s.value) return []
      const many = s.value.containers.length > 1
      const place = nameIn(s.value)
      return [
        ...s.value.alerts.map((a) => ({ id: `a${a.id}`, at: a.at, tone: a.severity === 'critical' ? 'crit' : 'warn', text: t('services.event.alert', { name: a.name }), to: '/alerts' })),
        ...page.data.value.events.map((e, i) => ({
          ...eventOf(e, i),
          ...(many && { detail: [place({ host: e.host, name: e.container }), e.kind === 'health' ? '' : e.detail].filter(Boolean).join(' · ') }),
          to: `/hosts/${encodeURIComponent(e.host)}/containers/${encodeURIComponent(e.container)}`,
        })),
      ].sort((a, b) => b.at - a.at)
    }),
    /** Frequent errors and warnings; null — the service has no logs */
    frequent: computed(() => logs.value.frequent),
    /** Filters of this service in "Logs" */
    logQuery: computed(() => {
      const x = row.value
      const { type, host, name, project } = logs.value.where ?? (x?.containers.length ? { type: ['container'], host: x.hosts, name: x.containers.map((c) => c.name) } : { name: [x?.name ?? ''], project: x?.project.id ? [x.project.id] : undefined })
      return Object.fromEntries(Object.entries({ type, host, name, project }).filter(([, v]) => v).map(([k, v]) => [k, v.join(',')]))
    }),
    /** Who else is in the same stack */
    neighbours: computed(() => (row.value ? neighboursOf(serviceRows.value, row.value) : [])),
    /** Ready-made rules: the hub does not offer them yet */
    rules: computed(() => null),
    setRule: () => {},
    points,
  }
}
