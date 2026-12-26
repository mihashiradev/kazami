// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { mayAnywhere, mayIn } from './alertList'
import { useAuth } from './auth'
import { containerList, hostList } from './fleet'
import { useList } from './list'
import { onChange } from './live'
import { askCount, countedProject, useCounting } from './counting'
import { lineOf } from './logs'
import { answerOf } from './metrics'
import { useProjects } from './projects'
import { sourceList } from './sourceList'
import { useTimeRange } from '@/composables/useTimeRange'
import { answersOf, choiceOf } from '@/lib/dashboards/counts'
import { uid } from '@/lib/dashboards/look'
import { shapeWidget, typeInfo } from '@/lib/dashboards/widgets'
import { choiceLink } from '@/lib/logCount'
import { t } from '@/i18n'

// Hub dashboards: the list, the open dashboard and the data of its widgets
const auth = useAuth()
const time = useTimeRange()
const { projects } = useProjects()
const params = () => ({ org: auth.org.value?.slug ?? '' })
const at = (id) => ({ ...params(), id })
const seconds = (ms) => String(ms / 1000)
const TITLE_MAX = 120

/** @template {{ updatedAt: string }} D @param {D} d */
const dashboardOf = (d) => ({ ...d, updatedAt: Date.parse(d.updatedAt) })
const EDITABLE = ['title', 'description', 'project', 'tags', 'icon', 'color', 'variables', 'widgets']
/** @returns {any} */
const bodyOf = (fields) => Object.fromEntries(EDITABLE.filter((k) => k in fields).map((k) => [k, fields[k]]))

export const dashboardList = useList(['dashboards'], async (org) =>
  mayAnywhere('dashboards', 'read') ? (await api('get', '/orgs/{org}/dashboards', { params: { org } })).items.map(dashboardOf) : [])

async function setFavorite(id, on) {
  await api(on ? 'put' : 'delete', '/orgs/{org}/dashboards/{id}/favorite', { params: at(id) })
  await dashboardList.read()
}
async function create(fields) {
  const { id } = await api('post', '/orgs/{org}/dashboards', {
    params: params(),
    body: { variables: [], widgets: [], ...bodyOf(fields) },
  })
  await (fields.favorite ? setFavorite(id, true) : dashboardList.read())
  return id
}

/** List of dashboards */
export function useDashboards() {
  dashboardList.use()
  const scopes = computed(() => [
    ...(mayIn('dashboards', null, 'write') ? [{ value: null, label: t('dashboards.form.everyone') }] : []),
    ...projects.value.filter((p) => mayIn('dashboards', p.id, 'write')).map((p) => ({ value: p.id, label: p.name })),
  ])
  return {
    list: dashboardList.items,
    ready: dashboardList.ready,
    failed: dashboardList.failed,
    canCreate: computed(() => scopes.value.length > 0),
    /** Where a dashboard can be created: null — shared */
    scopes,
    create,
    async duplicate(id) {
      const d = await api('get', '/orgs/{org}/dashboards/{id}', { params: at(id) })
      const title = t('dashboards.copyOf', { title: d.title })
      // A copy of someone else's dashboard is created where that is allowed
      const project = scopes.value.some((s) => s.value === d.project) ? d.project : (scopes.value[0]?.value ?? null)
      return create({ ...d, project, title: [...title].slice(0, TITLE_MAX).join(''), widgets: d.widgets.map((w) => ({ ...w, id: uid() })) })
    },
    async remove(id) {
      await api('delete', '/orgs/{org}/dashboards/{id}', { params: at(id) })
      await dashboardList.read()
    },
    setFavorite,
    /** Adds a widget to the end of a dashboard that is not open now */
    async addWidget(id, widget) {
      const add = async () => {
        const d = await api('get', '/orgs/{org}/dashboards/{id}', { params: at(id) })
        await api('patch', '/orgs/{org}/dashboards/{id}', { params: at(id), body: { widgets: [...d.widgets, widget] }, version: d.version })
      }
      await add().catch((e) => {
        if (e.status !== 412) throw e
        return add() // the dashboard changed between the read and the write
      })
      await dashboardList.read()
    },
    /** File contents: one dashboard or, without a number, all visible ones */
    exportFile: (id) =>
      id ? api('get', '/orgs/{org}/dashboards/{id}/export', { params: at(id) }) : api('get', '/orgs/{org}/dashboards/export', { params: params() }),
    /** An example Grafana file — demo only */
    sample: null,
    /** Import; dryRun — only show what will come out */
    async importFile(asked) {
      const answer = await api('post', '/orgs/{org}/dashboards/import', { params: params(), body: asked })
      if (!asked.dryRun) await dashboardList.read()
      return answer
    },
  }
}

/** The open dashboard: id is a function. An edit shows at once and goes to the hub right away */
export function useDashboard(id) {
  const d = shallowRef(/** @type {any} */ (null))
  const ready = ref(false)
  const failed = ref('')
  const notice = ref('')
  let round = 0
  let version = 0 // as on the hub, without edits not yet sent
  let waiting = 0
  let epoch = 0 // a refusal also cancels the edits waiting behind it: they were made on top of an unsaved one
  let queue = Promise.resolve()

  function show(answer) {
    version = answer.version
    d.value = dashboardOf(answer)
  }
  async function read() {
    const mine = ++round
    if (!id() || !params().org) return
    try {
      const answer = await api('get', '/orgs/{org}/dashboards/{id}', { params: at(id()) })
      if (mine === round) show(answer), (failed.value = '')
    } catch (e) {
      if (mine !== round) return
      if (e.status === 404) (d.value = null), (failed.value = '')
      else failed.value = e.text ?? String(e)
    }
    ready.value = true
  }
  watch(
    [id, () => auth.org.value?.id],
    () => {
      d.value = null
      ready.value = false
      notice.value = ''
      waiting = 0
      epoch++
      queue = Promise.resolve()
      read()
    },
    { immediate: true },
  )
  onChange(['dashboards'], () => !waiting && read())
  onScopeDispose(() => round++)

  return {
    d,
    ready,
    failed,
    /** The last edit was not saved: why */
    notice,
    canEdit: computed(() => !!d.value && mayIn('dashboards', d.value.project, 'write')),
    /** Edits go one by one; a refusal returns the screen to what the hub has */
    change(fields) {
      const target = id()
      const from = epoch
      const mine = ++round // a read already started is no longer needed: it would roll the screen back
      d.value = { ...d.value, ...fields }
      notice.value = ''
      waiting++
      const body = bodyOf(fields)
      if ('project' in body) body.project ??= '' // the hub has it empty — shared
      const sent = queue.then(async () => {
        try {
          if (from !== epoch) return
          const answer = await api('patch', '/orgs/{org}/dashboards/{id}', { params: at(target), body, version })
          if (target !== id()) return
          version = answer.version
          if (mine === round) show(answer)
        } catch (e) {
          if (target === id()) {
            epoch++
            notice.value = e.status === 412 ? t('dashboards.view.conflict') : t('dashboards.view.notSaved', { msg: e.text ?? String(e) })
            await read()
          }
          throw e
        } finally {
          if (target === id()) waiting = Math.max(0, waiting - 1)
        }
      })
      queue = sent.catch(() => {})
      return sent
    },
  }
}

// ——— What to choose from ———
const named = (list) => list.map((x) => ({ value: x, label: x }))
const LISTS = { host: hostList, container: containerList, service: sourceList }

/** Options for the lists of hosts, projects, containers and services; kinds — what will be needed */
export function useWidgetOptions(kinds) {
  const lists = [...new Set(kinds)].map((k) => LISTS[k]).filter(Boolean)
  for (const l of lists) l.use()
  return {
    ready: computed(() => lists.every((l) => l.ready.value || l.failed.value)),
    host: computed(() => named(hostList.items.value.map((h) => h.name))),
    project: computed(() => projects.value.map((p) => ({ value: p.id, label: p.name }))),
    container: computed(() => named([...new Set(containerList.items.value.map((c) => c.name))].sort())),
    service: computed(() => named([...new Set(sourceList.items.value.map((s) => s.resource['service.name']).filter(Boolean))].sort())),
  }
}

/**
 * Label values for variables; questions is a function, a list of { label, match, vars }.
 * of(question) is a list, and undefined while there is no answer.
 */
export function useLabelValues(questions) {
  const found = shallowRef(/** @type {Record<string, string[]>} */ ({}))
  const asked = new Set()
  const keyOf = (q) => JSON.stringify([params().org, q])
  let gone = false
  onScopeDispose(() => (gone = true))
  watch(
    () => (params().org ? questions().map(keyOf) : []),
    (keys) => {
      for (const key of keys) {
        if (asked.has(key)) continue
        asked.add(key)
        const [org, body] = JSON.parse(key)
        api('post', '/orgs/{org}/dashboards/values', { params: { org }, body })
          .then((res) => res.values, () => []) // without the list "all" remains; widgets will show the query error
          .then((values) => !gone && (found.value = { ...found.value, [key]: values }))
      }
    },
    { immediate: true },
  )
  return { of: (q) => found.value[keyOf(q)] }
}

// ——— Widget data ———
const TYPING_MS = 300
const COUNT_REST_MS = 60_000
const EMPTY = (widget) => ({ queries: [], ...shapeWidget(widget, []) })

/** A question to the hub is not asked again until it changes; the key is the question text */
function useAnswer(question, ask) {
  const answer = shallowRef(/** @type {any} */ (null))
  let stop = new AbortController()
  let timer
  watch(
    question,
    (q) => {
      clearTimeout(timer)
      stop.abort()
      const { signal } = (stop = new AbortController())
      if (!q) return void (answer.value = null)
      const go = async () => {
        try {
          const res = await ask(JSON.parse(q), signal)
          if (!signal.aborted) answer.value = res
        } catch (e) {
          if (!signal.aborted) answer.value = { error: (e.query ? `${e.query}: ` : '') + (e.text ?? String(e)) }
        }
      }
      // The first time at once, after that wait for the query to be typed
      if (answer.value) timer = setTimeout(go, TYPING_MS)
      else go()
    },
    { immediate: true },
  )
  onScopeDispose(() => {
    clearTimeout(timer)
    stop.abort()
  })
  return answer
}

const askedOf = ({ mode, preset, queries }) => (mode === 'preset' ? { mode, preset } : { mode, queries: queries.filter((q) => q.expr.trim()) })

/** Data of a metrics widget; widget and vars are functions. null while there is no data */
export function useWidgetData(widget, vars) {
  const isMetrics = () => typeInfo(widget().type).data === 'metrics'
  const isCount = () => widget().data.mode === 'count'
  const blank = () => widget().data.mode === 'promql' && !widget().data.queries.some((q) => q.expr.trim())
  const question = computed(() => {
    if (!isMetrics() || isCount() || !vars() || !params().org || blank()) return ''
    const { from, to, step } = time.range.value
    return JSON.stringify({ params: params(), range: { from, to, step }, data: askedOf(widget().data), vars: vars() })
  })
  const answer = useAnswer(question, async ({ params: where, range, data, vars: values }, signal) => {
    const res = await api('post', '/orgs/{org}/dashboards/render', {
      params: where,
      body: { data, vars: values, start: seconds(range.from), end: seconds(range.to), step: seconds(range.step) },
      signal,
    })
    return { vars: values, queries: res.queries, answers: res.queries.map((q) => ({ ...answerOf(q.answer, range), legend: q.legend })) }
  })
  // A log count is not recomputed on every refresh: it reads lines from disk
  const choice = computed(() => (isMetrics() && isCount() && vars() ? choiceOf(widget(), vars()) : null))
  const counting = useCounting(
    () => {
      const { from, to } = time.range.value
      return choice.value && params().org ? { same: [params().org, choice.value, to - from], at: { from, to } } : null
    },
    ({ same: [org, body], at: range }, signal) => askCount(org, body, new Date(range.from).toISOString(), new Date(range.to).toISOString(), signal),
    { typing: TYPING_MS, least: COUNT_REST_MS },
  )
  return computed(() => {
    if (!isMetrics()) return null
    if (isCount()) {
      if (!choice.value) return vars() ? EMPTY(widget()) : null
      const found = counting.answer.value
      const { from, to } = time.range.value
      const link = choiceLink(choice.value, { from: String(from), to: String(to) })
      if (counting.failed.value) return { ...EMPTY(widget()), link, error: counting.failed.value }
      return found && { queries: [], link, ...shapeWidget(widget(), answersOf(found, countedProject), vars()) }
    }
    if (blank()) return EMPTY(widget())
    const a = answer.value
    return a && (a.error ? { ...EMPTY(widget()), error: a.error } : { queries: a.queries, ...shapeWidget(widget(), a.answers, a.vars) })
  })
}

/** The hub sends the PromQL of a ready-made metric together with the data */
export const presetQuery = (_, data) => data?.queries[0]?.expr ?? ''

/** The last log lines for the widget's settings */
export function useWidgetLogs(options, vars) {
  const question = computed(() => {
    if (!vars() || !params().org) return ''
    const o = options()
    const name = /^\$(\w+)$/.exec(o.host ?? '')?.[1]
    const host = name && name in vars() ? vars()[name] : o.host
    const { from, to } = time.range.value
    return JSON.stringify({
      params: params(),
      body: {
        query: o.text?.trim() || undefined,
        level: o.levels?.length ? o.levels : undefined,
        host: host && host !== 'all' ? [host] : undefined,
        type: o.type ? [o.type] : undefined,
        from: new Date(from).toISOString(),
        to: new Date(time.live.value ? Math.max(to, time.state.now) : to).toISOString(),
        limit: Number(o.limit) || 50,
      },
    })
  })
  const answer = useAnswer(question, async (q, signal) => ({ lines: (await api('post', '/orgs/{org}/logs/search', { ...q, signal })).lines.map(lineOf) }))
  return {
    ready: computed(() => !!answer.value),
    failed: computed(() => answer.value?.error ?? ''),
    lines: computed(() => answer.value?.lines ?? []),
  }
}

export const EXAMPLES = [
  'host_cpu_usage_percent',
  'topk(5, container_memory_rss_bytes)',
  'sum by (project) (rate(log_lines_total{level="error"}[$window]))',
  'sum by (job) (rate(http_server_request_duration_seconds_count[$window]))',
]
