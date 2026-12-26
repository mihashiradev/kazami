// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { ApiError, api } from '../client'
import { alertList, firing, mayAnywhere, mayIn } from './alertList'
import { ruleList } from './alerting'
import { useAuth } from './auth'
import { hostList, hosts, projectOf } from './fleet'
import { useList } from './list'
import { useMetrics } from './metrics'
import { timesOf } from './charts'
import { usePage, usePoints } from './page'
import { useProjects } from './projects'
import { useTimeRange } from '@/composables/useTimeRange'
import { bodyOf, checkLanes, rowOf, todayIn, upParts } from '@/lib/checks'
import { lookBack } from '@/lib/lanes'

// Uptime checks: the hub and agents run them, here are the list, the page and public status pages
const auth = useAuth()
const metrics = useMetrics()
const { projects } = useProjects()
const { range, set: setRange } = useTimeRange()
const org = () => auth.org.value?.slug ?? ''
const at = (id) => ({ org: org(), id })
const today = () => todayIn(auth.org.value?.timezone)

/** The hub and agents check addresses: checks can be turned off for the whole hub */
export const checksOn = computed(() => auth.org.value?.checks !== false)

const checkList = useList(['checks', 'hosts'], async (slug) => (checksOn.value && mayAnywhere('hosts', 'read') ? (await api('get', '/orgs/{org}/checks', { params: { org: slug } })).items : []))
const pageList = useList(['checks'], async (slug) => (checksOn.value && auth.allowed('sources') ? (await api('get', '/orgs/{org}/status-pages', { params: { org: slug } })).items : []))

const rows = computed(() => checkList.items.value.map((c) => rowOf(c, projectOf, today())))
const canChange = (project) => mayIn('sources', project, 'write')

export function useChecks() {
  checkList.use()
  return {
    ready: checkList.ready, failed: checkList.failed, rows, canChange,
    canAdd: computed(() => mayAnywhere('sources', 'write')),
  }
}

/** What to choose from in the form: projects and hosts whose agents can run checks */
export function useCheckTargets() {
  hostList.use()
  return {
    projects: computed(() => projects.value.filter((p) => canChange(p.id))),
    noProject: computed(() => canChange(null)),
    hosts: computed(() => hosts.value.filter((h) => canChange(h.project)).map((h) => ({ name: h.name, reason: { on: '', off: 'off' }[h.checks] ?? 'old' }))),
  }
}

/** Ask the address once without saving anything */
export const tryCheck = (form) => api('post', '/orgs/{org}/checks/try', { params: { org: org() }, body: /** @type {any} */ (bodyOf(form)) })

/** A new check or an edit of an old one. Returns the id */
export async function saveCheck(old, form) {
  const body = /** @type {any} */ (bodyOf(form, { paused: old?.stateKey === 'paused' }))
  const { id } = old
    ? await api('put', '/orgs/{org}/checks/{id}', { params: at(old.id), body, version: old.version })
    : await api('post', '/orgs/{org}/checks', { params: { org: org() }, body })
  await checkList.read()
  return id
}
export async function pauseCheck(c, paused) {
  const { project, name, kind, target, options, intervalS, host } = c
  await api('put', '/orgs/{org}/checks/{id}', { params: at(c.id), body: { project: project.id, name, kind, target, options, intervalS, host, paused }, version: c.version })
  checkList.read()
}
export async function removeCheck(id) {
  await api('delete', '/orgs/{org}/checks/{id}', { params: at(id) })
  checkList.read()
}

// ——— Check page ———
const HOUR = 3_600_000
const NONE = { times: /** @type {number[]} */ ([]), up: /** @type {(number | null)[]} */ ([]), took: [], before: undefined, phases: {} }

/** Check series for the selected period. Look them up by its id: the name may have changed */
function useSeries(check) {
  const data = shallowRef(/** @type {any} */ (NONE))
  const failed = ref('')
  /** @type {AbortController | null} */
  let abort = null
  async function load() {
    const c = check()
    abort?.abort()
    if (!c) return void (data.value = NONE)
    const { signal } = (abort = new AbortController())
    const now = range.value
    const window = `[${Math.max(now.step / 1000, 2 * c.intervalS)}s]`
    const who = `{kz_check="${c.id}"}`
    const read = (expr, when) => metrics.run(expr, when, signal).then((r) => r.series)
    const took = `avg(avg_over_time(probe_duration_seconds${who}${window})) * 1000`
    const shift = lookBack(now.to - now.from)
    try {
      const [up, ms, phases, before] = await Promise.all([
        read(`avg(avg_over_time(probe_success${who}${window}))`, now),
        read(took, now),
        c.kind === 'http' ? read(`avg by (phase) (avg_over_time(probe_http_duration_seconds${who}${window})) * 1000`, now) : [],
        read(took, { ...now, from: now.from - shift, to: now.to - shift }).catch(() => []), // the page is still useful without the comparison
      ])
      if (signal.aborted) return
      const times = timesOf(now)
      const line = (series) => series[0]?.values ?? times.map(() => null)
      data.value = { times, up: line(up), took: line(ms), before: before[0]?.values, phases: Object.fromEntries(phases.map((s) => [s.labels.phase, s.values])) }
      failed.value = ''
    } catch (e) {
      if (!signal.aborted) failed.value = e.text ?? String(e)
    }
  }
  watch([() => check()?.id, () => check()?.intervalS, () => range.value.id], load, { immediate: true })
  onScopeDispose(() => abort?.abort())
  return { data, failed }
}

export function useCheckPage(id) {
  alertList.use()
  ruleList.use()
  pageList.use()
  const page = usePage(id, ['checks', 'hosts'], () => api('get', '/orgs/{org}/checks/{id}', { params: at(id()) }))
  const check = computed(() => page.data.value && rowOf(page.data.value, projectOf, today()))
  const { data, failed } = useSeries(() => page.data.value)
  return {
    state: page.state, failed: computed(() => page.failed.value || failed.value), check, reload: page.load,
    canChange: computed(() => !!check.value && canChange(check.value.project.id)),
    points: usePoints(data),
    drawn: computed(() => data.value.times.length > 0),
    lanes: computed(() => checkLanes(data.value)),
    parts: computed(() => upParts(data.value.up)),
    /** The check was just created: on a long period it has almost no points yet */
    closer: computed(() => {
      const span = range.value.to - range.value.from
      return check.value && span > 1.1 * HOUR && Date.now() - Date.parse(check.value.createdAt) < span / 8 ? () => setRange('1h') : null
    }),
    alerts: computed(() => firing.value.filter((a) => check.value && a.labels.check === check.value.name && a.labels.target === check.value.target).map((a) => ({ id: a.id, name: a.name, severity: a.severity }))),
    /** Whether the ready-made rule is on; null — the person cannot see rules */
    ruleOn: computed(() => (mayIn('alerts', null, 'read') && ruleList.ready.value ? ruleList.items.value.some((r) => r.template === 'check/down' && r.enabled) : null)),
    /** Status pages that include this check; null — the person cannot see pages */
    pages: computed(() => (auth.allowed('sources') ? pageList.items.value.filter((p) => p.checks.some((c) => c.id === id())) : null)),
  }
}

// ——— Status pages ———
export function useStatusPages() {
  checkList.use()
  pageList.use()
  return {
    ready: computed(() => pageList.ready.value && checkList.ready.value),
    failed: computed(() => pageList.failed.value || checkList.failed.value),
    pages: pageList.items, checks: rows,
    canRead: computed(() => auth.allowed('sources')),
    canChange: computed(() => auth.allowed('sources', 'write')),
    async save(old, { slug, title, text, enabled, checks }) {
      const body = { slug, title, text, enabled, checks }
      await (old ? api('put', '/orgs/{org}/status-pages/{id}', { params: at(old.id), body, version: old.version }) : api('post', '/orgs/{org}/status-pages', { params: { org: org() }, body }))
      await pageList.read()
    },
    async remove(id) {
      await api('delete', '/orgs/{org}/status-pages/{id}', { params: at(id) })
      await pageList.read()
    },
  }
}

const MINUTE = 60_000
/** A public status page: no sign-in, refreshes once a minute */
export function usePublicStatus(slug) {
  const page = shallowRef(/** @type {any} */ (null))
  const missing = ref(false)
  const off = ref(false)
  const failed = ref(false)
  async function load() {
    try {
      page.value = await api('get', '/status/{slug}', { params: { slug: slug() } })
      missing.value = off.value = failed.value = false
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) (page.value = null), (missing.value = true), (off.value = false)
      else if (e.code === 'checks_off') (page.value = null), (off.value = true), (missing.value = false)
      else failed.value = true
    }
  }
  watch(slug, load, { immediate: true })
  const timer = setInterval(() => !document.hidden && load(), MINUTE)
  const wake = () => !document.hidden && load()
  document.addEventListener('visibilitychange', wake)
  onScopeDispose(() => {
    clearInterval(timer)
    document.removeEventListener('visibilitychange', wake)
  })
  return { page, missing, off, failed }
}
