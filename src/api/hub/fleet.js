// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { INSTANCE } from './instance'
import { onChange } from './live'
import { useMetrics } from './metrics'
import { useProjects } from './projects'
import { useTimeRange } from '@/composables/useTimeRange'
import { containerState, splitImage, stateKey } from '@/lib/containerRows'
import { can } from '@/lib/rbac'
import { t } from '@/i18n'

// Hosts and containers of the hub. The lists are shared by all screens; reread together with the charts
// and at once when the hub reports a change.
const auth = useAuth()
const { projects } = useProjects()
const metrics = useMetrics()
const time = useTimeRange()
const org = () => auth.org.value?.slug ?? ''

export const hasAlerts = false // will appear together with the "Alerts" section

const MIN = 60_000
const minutes = (iso) => (iso ? Math.max(0, Math.floor((Date.now() - Date.parse(iso)) / MIN)) : null)
export const NO_PROJECT = { id: null, name: t('sources.tokens.noProject'), letter: '–', tint: 'ink' }
export const projectOf = (id) => projects.value.find((p) => p.id === id) ?? (id ? { ...NO_PROJECT, id, name: id } : NO_PROJECT)
/** A right to the hosts of a project, or of the whole organization if there is no project */
export const may = (project, level) =>
  project ? can({ perms: projects.value.find((p) => p.id === project)?.permissions }, 'hosts', level) : auth.allowed('hosts', level)

const RELEASE = /^v?\d+\.\d+/
const notesOf = (h) => [
  ...(h.hostname !== h.name ? [t('hosts.simple.sameName', { name: h.hostname })] : []),
  ...(h.unknownProject ? [t('hosts.simple.unknownProject', { name: h.unknownProject })] : []),
  ...(h.insecureTls ? [t('hosts.simple.insecure')] : []),
  ...h.problems.map((p) => `${t(`hosts.problem.${p.code}`)}: ${p.detail}`),
]
const gib = (bytes) => {
  const v = bytes / 1024 ** 3
  return v < 10 ? Math.round(v * 10) / 10 : Math.round(v)
}

/** A host row from the hub response */
export function hostRowOf(h, trend = []) {
  const m = h.metrics
  const notes = notesOf(h)
  return {
    host: {
      id: h.name, project: h.project, os: h.os, arch: h.arch, kernel: h.kernel, cpu: h.cpuModel, cores: h.cpuCores, ramGb: gib(h.memoryBytes), tags: h.tags,
      ip: h.ips[0] ?? '—', agent: h.agentVersion, docker: h.dockerVersion, online: h.online, containers: h.containers,
      silentMin: minutes(h.lastSeenAt), uptimeMin: minutes(h.bootAt),
    },
    id: h.name,
    project: projectOf(h.project),
    status: !h.online ? 'off' : h.containers.failing || notes.length ? 'warn' : 'ok',
    cpu: m.cpu, mem: m.memory, disk: m.disk, load: m.load, temp: m.celsius,
    net: m.network == null ? null : (m.network * 8) / 1e6,
    trend,
    alerts: 0,
    problem: !h.online || h.containers.failing > 0,
    ctrDown: h.containers.failing,
    agentOld: RELEASE.test(h.agentVersion) && RELEASE.test(INSTANCE.version) && h.agentVersion !== INSTANCE.version,
    notes,
  }
}

const STATUS = { ok: 'running', unhealthy: 'running', restarting: 'restarting', exited: 'exited', stopped: 'stopped', silent: 'unknown' }
const MB = 1024 ** 2
function reasonOf(c) {
  if (c.state === 'unhealthy') return t('containers.reason.unhealthy')
  if (c.state === 'stopped') return c.status === 'created' ? t('containers.reason.created') : c.exitCode ? t('containers.reason.stopped') : t('containers.reason.finished')
  if (c.state !== 'exited' && c.state !== 'restarting') return ''
  const why = c.oomKilled ? t('containers.reason.oom') : c.exitCode ? t('containers.reason.code', { n: c.exitCode }) : ''
  return [why, c.lastLine, c.removedAt && t('containers.reason.removed')].filter(Boolean).join(' · ')
}
const portText = (p) => (p.host ? `${p.host}:${p.container}` : String(p.container)) + (p.protocol === 'tcp' ? '' : `/${p.protocol}`)

/** A container row from the hub response */
export function containerRowOf(c, hostStatus = 'ok') {
  const running = c.status === 'running'
  const at = running ? c.startedAt : (c.finishedAt ?? c.startedAt)
  const limit = c.metrics.memoryLimit
  const row = {
    id: `${c.host}/${c.name}`, name: c.name, host: c.host, hostStatus, project: projectOf(c.project),
    cid: c.id.slice(0, 12), image: c.image.startsWith('sha256:') ? c.image.slice(0, 19) : c.image, ...splitImage(c.image), compose: c.compose, network: c.networks.join(', ') || '—',
    ports: [...new Set(c.ports.map(portText))], restartPolicy: c.restartPolicy || 'no',
    status: STATUS[c.state], health: c.health, paused: c.state === 'stopped' && c.status === 'paused', restarts: c.restarts, reason: reasonOf(c),
    startedMin: minutes(at), sinceMin: minutes(at) ?? 0, removed: !!c.removedAt,
    cpuNow: c.metrics.cpu, memNow: c.metrics.memory == null ? null : c.metrics.memory / MB, memLimitMb: limit == null ? null : limit / MB,
    memRatio: c.metrics.memory == null || !limit ? null : c.metrics.memory / limit,
  }
  return { ...row, state: containerState(row), stateKey: stateKey(row) }
}

// ——— Loading: while someone needs the list ———
function useList(topic, load) {
  const items = shallowRef(/** @type {any[]} */ ([]))
  const ready = ref(false)
  const failed = ref('')
  let users = 0
  let round = 0
  async function read() {
    const mine = ++round
    const slug = org()
    if (!slug) return
    try {
      const list = await load(slug)
      if (mine !== round || slug !== org()) return
      items.value = list
      Object.assign(ready, { value: true }), (failed.value = '')
    } catch (e) {
      if (mine === round) failed.value = e.text ?? String(e)
    }
  }
  watch(
    () => auth.org.value?.id,
    () => {
      round++
      items.value = []
      ready.value = false
      if (users) read()
    },
  )
  watch(() => time.state.now, () => users && read())
  return {
    items, ready, failed, read,
    use() {
      users++
      onScopeDispose(() => users--)
      read()
      onChange([topic], read)
    },
  }
}

const hostList = useList('hosts', async (slug) => (await api('get', '/orgs/{org}/hosts', { params: { org: slug } })).items)
const containerList = useList('containers', async (slug) => (await api('get', '/orgs/{org}/containers', { params: { org: slug } })).items)
export const hosts = hostList.items
export const loadHosts = hostList.read

// CPU trends for cards and the table: one coarse query for the whole fleet
const TREND_POINTS = 32
const trends = shallowRef(/** @type {Record<string, (number | null)[]>} */ ({}))
let trendUsers = 0
let trendRound = 0
let trendAt = 0
let trendStep = 0
async function loadTrends() {
  const { from, to } = time.range.value
  const step = Math.max(15_000, Math.ceil((to - from) / TREND_POINTS / 15_000) * 15_000)
  const end = Math.floor(to / 15_000) * 15_000 // the last bucket runs up to now, even if the step is hours
  trendAt = Date.now()
  trendStep = step
  const mine = ++trendRound
  const res = await metrics.run(`avg_over_time(host_cpu_usage_percent[${step / 1000}s])`, { from: end - TREND_POINTS * step, to: end, step }).catch(() => null)
  if (res && mine === trendRound) trends.value = Object.fromEntries(res.series.map((s) => [s.labels.host, s.values]))
}
watch([() => time.range.value.id, () => auth.org.value?.id], () => trendUsers && loadTrends())
// The trend shifts with time, but there is no point rereading it more often than the step
watch(() => time.state.now, () => trendUsers && Date.now() - trendAt > Math.min(trendStep, 300_000) && loadTrends())

const rows = computed(() => hosts.value.map((h) => hostRowOf(h, trends.value[h.name])))
export function useFleet() {
  hostList.use()
  trendUsers++
  onScopeDispose(() => trendUsers--)
  loadTrends()
  return {
    ready: hostList.ready,
    failed: hostList.failed,
    /** Projects for filters and groups; "No project" — if there are such hosts */
    projects: computed(() => [...projects.value, ...(hosts.value.some((h) => !h.project) ? [NO_PROJECT] : [])]),
    canAdd: computed(() => may(null, 'write') || projects.value.some((p) => may(p.id, 'write'))),
    rows,
  }
}

const statusOf = computed(() => Object.fromEntries(rows.value.map((r) => [r.id, r.status])))
const containerRows = computed(() => containerList.items.value.map((c) => containerRowOf(c, statusOf.value[c.host])))
export function useFleetContainers() {
  containerList.use()
  hostList.use() // status dots of groups by host
  return { ready: containerList.ready, failed: containerList.failed, rows: containerRows }
}
