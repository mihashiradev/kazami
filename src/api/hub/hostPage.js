// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { alertList, firing } from './alertList'
import { useLogBars, usePresetCharts } from './charts'
import { NO_PROJECT, containerRowOf, hostRowOf, may } from './fleet'
import { onChange } from './live'
import { useProjects } from './projects'
import { useTimeRange } from '@/composables/useTimeRange'
import { valueText } from '@/lib/alerting'
import { isProblem } from '@/lib/containerRows'
import { bytesMb } from '@/lib/format'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Host and container pages: info, charts from presets and events
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const time = useTimeRange()

/** Times of chart points: labels, the highlighted window and zooming to it */
function usePoints(data) {
  const times = computed(() => data.value.times)
  return {
    tips: computed(() => times.value.map((ms) => stamp(ms))),
    timeAt: (i) => times.value[i],
    period: computed(() => time.range.value.id),
    zoom: (from, to) => time.setCustom(from, to),
    logs: true,
    live: computed(() => time.state.autoRefresh),
  }
}

/** Page data: reread together with the charts and on hub events */
function usePage(key, topics, read) {
  const data = shallowRef(/** @type {any} */ (null))
  const state = ref('loading') // loading | ready | missing
  const failed = ref('')
  let round = 0
  async function load() {
    const mine = ++round
    if (!org()) return
    try {
      const found = await read()
      if (mine !== round) return
      data.value = found
      state.value = 'ready'
      failed.value = ''
    } catch (e) {
      if (mine !== round) return
      if (e.status === 404) (data.value = null), (state.value = 'missing')
      else failed.value = e.text ?? String(e)
    }
  }
  watch([key, () => auth.org.value?.id], () => ((data.value = null), (state.value = 'loading'), load()), { immediate: true })
  watch(() => time.state.now, load)
  onChange(topics, load)
  onScopeDispose(() => round++)
  return { data, state, failed, load }
}

const GB = 1024 ** 3
const MB = 1024 ** 2
const MBIT = 1e6 / 8
const scaled = (values, scale) => (scale === 1 ? values : values.map((v) => (v == null ? null : v / scale)))

/**
 * Series of a preset for a chart.
 * @param {Record<string, any>} rows series by legend key
 * @param {{ scale?: number, order?: string[], name?: (key: string) => string }} [how]
 */
function seriesOf(rows = {}, { scale = 1, order, name = (k) => k } = {}) {
  const keys = order ? order.filter((k) => rows[k]) : Object.keys(rows).sort()
  return keys.map((k) => ({ name: name(k), values: scaled(rows[k], scale) }))
}

/** The previous time as one line: the sum of series or one of them; undefined — there was no data then */
function prevOf(rows = {}, { scale = 1, key = '' } = {}) {
  const lists = key ? [rows[key]].filter(Boolean) : Object.values(rows)
  if (!lists.some((l) => l.some((v) => v != null))) return undefined
  return scaled(lists[0].map((_, i) => (lists.every((l) => l[i] == null) ? null : lists.reduce((n, l) => n + (l[i] ?? 0), 0))), scale)
}

const HOST_COMPARE = ['host_cpu_modes', 'host_load_avg', 'host_mem_kinds']
const HOST_PRESETS = ['host_cpu_modes', 'host_load_avg', 'host_mem_kinds', 'host_swap', 'host_disk', 'host_disk_io', 'host_traffic', 'host_tcp', 'host_temp', 'host_disk_temp', 'host_fans', 'host_battery', 'host_procs', 'host_gpu', 'host_gpu_mem', 'host_gpu_temp', 'host_gpu_power']

/** Sections of the host page; charts without data are not shown (no sensors — no temperature) */
function hostSections(host, { byId: p, before }) {
  const limit = (v) => ({ value: v, label: t('hosts.detail.threshold', { v: `${v} %` }) })
  const names = (map) => (k) => map[k] ?? k
  const swap = seriesOf(p.host_swap, { scale: GB, name: () => t('hosts.detail.used') })
  const sections = [
    {
      id: 'cpu',
      title: t('hosts.detail.cpu'),
      charts: [
        { id: 'cpu-usage', title: t('hosts.detail.cpuUsage'), unit: '%', decimals: 1, stacked: true, max: 100, threshold: limit(90), prev: prevOf(before.host_cpu_modes), series: seriesOf(p.host_cpu_modes, { order: ['user', 'system', 'iowait', 'steal', 'softirq', 'nice', 'irq'] }) },
        { id: 'cpu-load', title: 'Load average', unit: '', decimals: 2, threshold: { value: host.cores, label: t('hosts.detail.cores', host.cores) }, prev: prevOf(before.host_load_avg, { key: '1' }), series: seriesOf(p.host_load_avg, { order: ['1', '5', '15'], name: (n) => t('format.min', { n }) }) },
      ],
    },
    {
      id: 'mem',
      title: t('hosts.chart.memory'),
      charts: [
        { id: 'mem-usage', title: t('hosts.detail.ram'), unit: t('hosts.unit.gb'), decimals: 1, stacked: true, max: host.ramGb, prev: prevOf(before.host_mem_kinds, { scale: GB, key: 'apps' }), series: seriesOf(p.host_mem_kinds, { scale: GB, order: ['apps', 'cache', 'buffers'], name: names({ apps: t('hosts.detail.memApps'), cache: t('hosts.detail.memCache'), buffers: t('hosts.detail.memBuffers') }) }) },
        { id: 'mem-swap', title: 'Swap', unit: t('hosts.unit.gb'), decimals: 2, series: swap.filter((s) => s.values.some(Boolean)) },
      ],
    },
    {
      id: 'disk',
      title: t('hosts.chart.disk'),
      charts: [
        { id: 'disk-space', title: t('hosts.detail.diskSpace'), unit: '%', decimals: 1, max: 100, threshold: limit(90), series: seriesOf(p.host_disk) },
        { id: 'disk-io', title: t('hosts.detail.diskIo'), unit: t('hosts.unit.mbps'), decimals: 1, series: seriesOf(p.host_disk_io, { scale: MB, order: ['read', 'write'], name: names({ read: t('hosts.chart.read'), write: t('hosts.chart.write') }) }) },
      ],
    },
    {
      id: 'net',
      title: t('hosts.chart.network'),
      charts: [
        { id: 'net-traffic', title: t('hosts.detail.trafficAll'), unit: t('hosts.unit.mbit'), decimals: 1, series: seriesOf(p.host_traffic, { scale: MBIT, order: ['in', 'out'], name: names({ in: t('hosts.detail.netIn'), out: t('hosts.detail.netOut') }) }) },
        { id: 'net-tcp', title: t('hosts.detail.tcp'), unit: '', decimals: 0, series: seriesOf(p.host_tcp) },
      ],
    },
    {
      id: 'system',
      title: t('hosts.detail.system'),
      charts: [
        { id: 'temp', title: t('hosts.detail.temp'), unit: '°C', decimals: 0, threshold: { value: 80, label: t('hosts.detail.threshold', { v: '80 °C' }) }, series: seriesOf(p.host_temp, { order: ['package'] }) },
        { id: 'disk-temp', title: t('hosts.detail.diskTemp'), unit: '°C', decimals: 0, series: seriesOf(p.host_disk_temp) },
        { id: 'fans', title: t('hosts.detail.fans'), unit: t('hosts.unit.rpm'), decimals: 0, series: seriesOf(p.host_fans) },
        { id: 'battery', title: t('hosts.detail.battery'), unit: '%', decimals: 0, max: 100, series: seriesOf(p.host_battery) },
        { id: 'procs', title: t('hosts.detail.procs'), unit: '', decimals: 0, series: seriesOf(p.host_procs, { order: ['running', 'blocked'], name: names({ running: t('hosts.detail.procsRunning'), blocked: t('hosts.detail.procsBlocked') }) }) },
      ],
    },
  ]
  sections.splice(-1, 0, {
    id: 'gpu',
    title: t('hosts.detail.gpu'),
    charts: [
      { id: 'gpu-usage', title: t('hosts.detail.gpuUsage'), unit: '%', decimals: 0, max: 100, series: seriesOf(p.host_gpu) },
      { id: 'gpu-mem', title: t('hosts.detail.gpuMem'), unit: t('hosts.unit.gb'), decimals: 1, series: seriesOf(p.host_gpu_mem, { scale: GB }) },
      { id: 'gpu-temp', title: t('hosts.host.temp'), unit: '°C', decimals: 0, series: seriesOf(p.host_gpu_temp) },
      { id: 'gpu-power', title: t('hosts.detail.gpuPower'), unit: t('hosts.unit.watt'), decimals: 0, series: seriesOf(p.host_gpu_power) },
    ],
  })
  return sections.map((s) => ({ ...s, charts: s.charts.filter((c) => c.series.length) })).filter((s) => s.charts.length)
}

export function useHostPage(id) {
  alertList.use()
  const { projects } = useProjects()
  const page = usePage(id, ['hosts', 'containers'], async () => {
    const [host, boxes, storage] = await Promise.all([
      api('get', '/orgs/{org}/hosts/{id}', { params: { org: org(), id: id() } }),
      api('get', '/orgs/{org}/containers', { params: { org: org() }, query: { host: id() } }),
      api('get', '/orgs/{org}/hosts/{id}/storage', { params: { org: org(), id: id() } }),
    ])
    return { host, boxes: boxes.items, storage: storage.items }
  })
  const row = computed(() => page.data.value && hostRowOf(page.data.value.host))
  const { data, failed } = usePresetCharts(() => (row.value ? { host: row.value.id } : null), HOST_PRESETS, HOST_COMPARE)
  const logs = useLogBars(() => (row.value ? { host: [row.value.id] } : null))
  const change = async (project) => {
    await api('patch', '/orgs/{org}/hosts/{id}', { params: { org: org(), id: row.value.id }, body: { project } })
    await page.load()
  }
  return {
    state: page.state,
    failed: computed(() => page.failed.value || failed.value),
    /** The host was opened by an old name — here is the new one */
    renamed: computed(() => (row.value && row.value.id !== id() ? row.value.id : null)),
    row,
    points: usePoints(data),
    sections: computed(() => hostSections(row.value.host, data.value)),
    /** Log lines of the host and its containers per bar; null — no logs */
    logs,
    /** Disks, arrays and pools: empty if the agent does not know about them */
    storage: computed(() => page.data.value?.storage ?? []),
    containers: computed(() => page.data.value.boxes.map((c) => containerRowOf(c, row.value.status))),
    alerts: computed(() =>
      firing.value
        .filter((a) => a.labels.host === row.value?.id)
        .map((a) => ({ id: a.id, name: a.name, severity: a.severity, value: valueText(a.value, a.unit), sinceMin: Math.max(0, Math.round((time.state.now - Date.parse(a.firedAt ?? a.since)) / 60_000)) })),
    ),
    /** Move to another project or remove; null — no rights */
    manage: computed(() =>
      row.value && may(row.value.host.project, 'write')
        ? {
            projects: [...projects.value.filter((p) => may(p.id, 'write')), ...(may(null, 'write') ? [NO_PROJECT] : [])],
            move: change,
            logs: page.data.value.host.logs,
            setLogs: async (logs) => {
              await api('put', '/orgs/{org}/hosts/{id}/logs', { params: { org: org(), id: row.value.id }, body: logs })
              await page.load()
            },
            remove: () => api('delete', '/orgs/{org}/hosts/{id}', { params: { org: org(), id: row.value.id } }),
          }
        : null,
    ),
  }
}

const TONES = { die: 'crit', oom: 'crit', restart: 'warn', start: 'ok', create: 'ok' }
function eventOf(e, i) {
  const bad = e.kind === 'health' && e.detail === 'unhealthy'
  const key = e.kind === 'health' ? (bad ? 'unhealthy' : 'healthy') : e.kind
  return {
    id: `${e.at}-${i}`,
    at: Date.parse(e.at),
    tone: e.kind === 'health' ? (bad ? 'warn' : 'ok') : (TONES[e.kind] ?? 'off'),
    text: e.kind === 'restart' ? t('containers.event.restart', e.times) : t(`containers.event.${key}`, { code: e.exitCode }),
    detail: e.kind === 'health' ? '' : e.detail,
  }
}

const CALM = 30 * 60_000 // longer without crashes means it is already another failure
/** A failure still going on: { at, tone }. The start is the first crash in a series or the first failed check */
function incidentOf(c, events) {
  if (!isProblem(c)) return null
  const tone = c.stateKey === 'unhealthy' ? 'warn' : 'crit'
  const mine = events
    .filter((e) => (tone === 'warn' ? e.kind === 'health' : ['die', 'oom', 'restart'].includes(e.kind)))
    .map((e) => ({ at: Date.parse(e.at), good: e.kind === 'health' && e.detail !== 'unhealthy' }))
    .sort((a, b) => b.at - a.at)
  let at = null
  for (const e of mine) {
    if (e.good || (tone === 'crit' && at != null && at - e.at > CALM)) break
    at = e.at
  }
  // A failing check without an event has no known start: startedAt is the launch, not the failure
  return at == null && tone === 'warn' ? null : { at: at ?? Date.now() - c.sinceMin * 60_000, tone }
}

const CONTAINER_PRESETS = ['ctr_cpu', 'ctr_mem', 'ctr_traffic', 'ctr_disk_io']
function containerCharts(c, { byId: p, before }) {
  const ways = { in: t('containers.chart.rx'), out: t('containers.chart.tx'), read: t('hosts.chart.read'), write: t('hosts.chart.write') }
  const name = (k) => ways[k]
  const cap = c.memLimitMb
  return [
    { id: 'ctr-cpu', title: 'CPU', unit: '%', decimals: 1, prev: prevOf(before.ctr_cpu), series: seriesOf(p.ctr_cpu, { name: () => t('containers.chart.usage') }) },
    {
      id: 'ctr-mem', title: t('hosts.chart.memory'), unit: t('hosts.unit.mb'), decimals: 0,
      threshold: cap ? { value: cap, label: t('containers.chart.limit', { v: bytesMb(cap) }) } : null,
      prev: prevOf(before.ctr_mem, { scale: MB }),
      series: seriesOf(p.ctr_mem, { scale: MB, name: () => 'RSS' }),
    },
    { id: 'ctr-net', title: t('hosts.chart.network'), unit: t('hosts.unit.kbps'), decimals: 1, series: seriesOf(p.ctr_traffic, { scale: 1024, order: ['in', 'out'], name }) },
    { id: 'ctr-io', title: t('hosts.chart.disk'), unit: t('hosts.unit.mbps'), decimals: 2, series: seriesOf(p.ctr_disk_io, { scale: MB, order: ['read', 'write'], name }) },
  ].filter((x) => x.series.some((s) => s.values.some((v) => v != null)))
}

export function useContainerPage(hostId, name) {
  const page = usePage(() => `${hostId()}/${name()}`, ['hosts', 'containers'], async () => {
    const params = { org: org(), id: hostId(), name: name() }
    const [host, box, events] = await Promise.all([
      api('get', '/orgs/{org}/hosts/{id}', { params: { org: org(), id: hostId() } }),
      api('get', '/orgs/{org}/hosts/{id}/containers/{name}', { params }),
      api('get', '/orgs/{org}/hosts/{id}/containers/{name}/events', { params }),
    ])
    return { host, box, events: events.items }
  })
  const host = computed(() => page.data.value && hostRowOf(page.data.value.host).host)
  const c = computed(() => page.data.value && containerRowOf(page.data.value.box))
  const { data, failed } = usePresetCharts(() => (c.value ? { host: c.value.host, container: c.value.name } : null), CONTAINER_PRESETS, ['ctr_cpu', 'ctr_mem'])
  const logs = useLogBars(() => (c.value ? { type: ['container'], host: [c.value.host], name: [c.value.name] } : null))
  return {
    state: page.state,
    failed: computed(() => page.failed.value || failed.value),
    renamed: computed(() => (host.value && host.value.id !== hostId() ? host.value.id : null)),
    host,
    c,
    points: usePoints(data),
    charts: computed(() => containerCharts(c.value, data.value)),
    logs,
    /** A failure still going on: { at, tone } */
    incident: computed(() => incidentOf(c.value, page.data.value.events)),
    events: computed(() => page.data.value.events.map(eventOf)),
    /** Start, stop or restart; the response comes when the agent has finished */
    act: (action) => api('post', '/orgs/{org}/hosts/{id}/containers/{name}/actions', { params: { org: org(), id: c.value.host, name: c.value.name }, body: { action } }),
  }
}
