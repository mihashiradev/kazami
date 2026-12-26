import { computed, reactive, ref, watch } from 'vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { allContainers } from '@/data/containerRowsMock'
import { presetExpr, seeds, widgetQueries } from '@/data/dashboardsMock'
import grafanaSample from '../../../internal/service/dashboards/testdata/grafana/classic.json?raw'
import { amountKey } from '@/data/amountMock'
import { metricStore } from '@/data/metricsMock'
import { HOSTS, PROJECTS } from '@/data/mock'
import { answersOf, choiceOf } from '@/lib/dashboards/counts'
import { uid } from '@/lib/dashboards/look'
import { shapeWidget, substitute, typeInfo } from '@/lib/dashboards/widgets'
import { choiceLink } from '@/lib/logCount'
import { LEVELS } from '@/lib/logFields'
import { LOG_SOURCES, logMatrix, scanLogs } from '@/lib/logStore'
import { evaluate } from '@/lib/promql/evaluate'
import { unitOf } from '@/lib/promql/format'
import { PromqlError, parse } from '@/lib/promql/parse'
import { t } from '@/i18n'
import { countChoice, countedProject } from './logCounts'
import { fileOf, inQuery, readFile } from './dashboardFile'
import { typeAnswer } from './services'

// The same dashboards as in hub/dashboards.js, on demo data: stored in this browser's localStorage
const KEY = amountKey('kazami:dashboards:v1')

function load() {
  try {
    const raw = window.localStorage.getItem(KEY)
    if (raw) return JSON.parse(raw)
  } catch {
    /* corrupted data: start from the initial dashboards */
  }
  return seeds()
}
const state = reactive({ list: load() })
watch(
  () => state.list,
  (list) => {
    try {
      window.localStorage.setItem(KEY, JSON.stringify(list))
    } catch {
      /* no space or access: changes live until reload */
    }
  },
  { deep: true },
)
const find = (id) => state.list.find((d) => d.id === id) ?? null
const copyOf = (x) => JSON.parse(JSON.stringify(x))

/** List of dashboards */
export function useDashboards() {
  const tel = useTelemetry()
  return {
    list: computed(() => state.list.map((d) => ({ project: null, ...d, types: d.widgets.map((w) => w.type) }))),
    ready: ref(true),
    failed: ref(''),
    canCreate: computed(() => true),
    /** Where a dashboard can be created: null — shared */
    scopes: computed(() => [{ value: null, label: t('dashboards.form.everyone') }, ...PROJECTS.map((p) => ({ value: p.id, label: p.name }))]),
    async create(fields) {
      const now = Date.now()
      const d = { id: uid('d'), variables: [], widgets: [], ...fields, createdAt: now, updatedAt: now }
      state.list.unshift(d)
      return d.id
    },
    async duplicate(id) {
      const d = find(id)
      const now = Date.now()
      const copy = { ...copyOf(d), id: uid('d'), title: t('dashboards.copyOf', { title: d.title }), favorite: false, createdAt: now, updatedAt: now }
      copy.widgets.forEach((w) => (w.id = uid()))
      state.list.unshift(copy)
      return copy.id
    },
    async remove(id) {
      const i = state.list.findIndex((d) => d.id === id)
      if (i >= 0) state.list.splice(i, 1)
    },
    async setFavorite(id, on) {
      const d = find(id)
      if (d) d.favorite = on
    },
    async addWidget(id, widget) {
      const d = find(id)
      d.widgets.push(copyOf(widget))
      d.updatedAt = Date.now()
    },
    /** File contents: one dashboard or, without a number, all visible ones */
    exportFile: async (id) => fileOf(id ? [find(id)] : state.list),
    /** Example Grafana file */
    sample: () => grafanaSample,
    /** Import; dryRun — only show what will come out */
    async importFile({ dryRun, ...asked }) {
      const answer = readFile(asked, state.list, tel)
      if (dryRun) return answer
      const now = Date.now()
      answer.dashboards.forEach((one, i) => {
        const place = asked.to?.[i] ?? {}
        if (place.skip) return
        const { same, id, project, grafana, ...fields } = one
        const old = place.replace && find(place.replace)
        if (old) Object.assign(old, fields, { updatedAt: now })
        else state.list.unshift({ ...fields, project, id: uid('d'), favorite: false, createdAt: now, updatedAt: now })
        one.id = old ? old.id : state.list[0].id
      })
      return answer
    },
  }
}

/** The open dashboard: id is a function */
export function useDashboard(id) {
  return {
    d: computed(() => find(id())),
    ready: ref(true),
    failed: ref(''),
    /** The last edit was not saved: why */
    notice: ref(''),
    canEdit: computed(() => true),
    async change(fields) {
      const d = find(id())
      if (d) Object.assign(d, copyOf(fields), { updatedAt: Date.now() })
    },
  }
}

/** What to choose hosts, projects, containers and services from; kinds is what will be needed */
export function useWidgetOptions() {
  const named = (list) => list.map((x) => ({ value: x, label: x }))
  return {
    ready: ref(true),
    host: computed(() => named(HOSTS.map((h) => h.id))),
    project: computed(() => PROJECTS.map((p) => ({ value: p.id, label: p.name }))),
    container: computed(() => named([...new Set(allContainers().map((c) => c.name))].sort())),
    service: computed(() => named(LOG_SOURCES.filter((s) => s.type === 'service').map((s) => s.name))),
  }
}

/** Label values for variables: of({ label, match, vars }) → list */
export function useLabelValues() {
  const tel = useTelemetry()
  return {
    of({ label, match, vars }) {
      const store = metricStore(tel)
      try {
        const series = match ? evaluate(parse(inQuery(match, vars)), store).series : store.names().flatMap((name) => store.series(name))
        return [...new Set(series.map((s) => s.labels[label]).filter(Boolean))].sort()
      } catch {
        return []
      }
    },
  }
}

function count(widget, tel, vars) {
  const choice = choiceOf(widget, vars)
  if (!choice) return { queries: [], ...shapeWidget(widget, []) }
  const M = logMatrix(tel)
  const link = choiceLink(choice, { from: String(M.start), to: String(M.end) })
  try {
    return { queries: [], link, ...shapeWidget(widget, answersOf(countChoice(M, choice, M.start, M.end), countedProject), vars) }
  } catch (e) {
    if (!e.text) throw e
    return { queries: [], link, ...shapeWidget(widget, []), error: e.text }
  }
}

function run(widget, tel, vars) {
  if (widget.data.mode === 'count') return count(widget, tel, vars)
  const store = { ...metricStore(tel), has: () => true } // as on the hub: no metric simply means no data
  const answers = []
  const queries = widgetQueries(widget).map((q) => ({ ...q, resolved: inQuery(q.expr, { window: '5m', range: '1h', ...vars }) }))
  for (const [k, q] of queries.entries()) {
    const own = typeAnswer(q.resolved)
    if (own) {
      const { points, step } = tel.period.value
      answers.push({ times: Array.from({ length: points }, (_, i) => tel.timeAt(0) + i * step * 60_000), unit: 'none', legend: q.legend, series: [{ labels: {}, values: own }] })
      continue
    }
    try {
      const ast = parse(q.resolved)
      const res = evaluate(ast, store)
      answers.push({ times: store.times, unit: unitOf(ast), legend: q.legend, warnings: [...res.warnings], series: res.kind === 'scalar' ? [{ labels: {}, values: res.values }] : res.series })
    } catch (e) {
      return { queries, error: e instanceof PromqlError ? `${String.fromCharCode(65 + k)}: ${e.message}` : e.message }
    }
  }
  return { queries, ...shapeWidget(widget, answers, vars) }
}

/** Data of a metrics widget; widget and vars are functions. null while there is no data */
export function useWidgetData(widget, vars) {
  const tel = useTelemetry()
  return computed(() => {
    void tel.state.anchor
    return typeInfo(widget().type).data === 'metrics' && vars() ? run(widget(), tel, vars()) : null
  })
}

/** PromQL of a ready metric, for the wizard */
export const presetQuery = (widget) => (widget.data.mode === 'preset' ? presetExpr(widget.data.preset) : '')

/** The last log lines for the widget's settings */
export function useWidgetLogs(options, vars) {
  const tel = useTelemetry()
  return {
    ready: ref(true),
    failed: ref(''),
    lines: computed(() => {
      void tel.state.anchor
      const M = logMatrix(tel)
      const o = options()
      const host = substitute(o.host ?? '', vars() ?? {})
      const re = host && host !== '.*' ? new RegExp(`^(?:${host})$`) : null
      const levels = o.levels?.length ? o.levels : LEVELS
      return scanLogs(M, {
        sources: LOG_SOURCES.filter((s) => (!re || re.test(s.host ?? '')) && (!o.type || s.type === o.type) && (!o.project || o.project === 'all' || s.project?.id === o.project)),
        levelMask: LEVELS.map((l) => levels.includes(l)),
        text: o.text ?? '',
        from: M.start,
        to: M.end,
        limit: Number(o.limit) || 50,
        budget: 40000,
      }).lines
    }),
  }
}

export const EXAMPLES = [
  'host_cpu_usage_percent',
  'topk(5, container_memory_rss_bytes)',
  'sum by (project) (rate(log_lines_total{level="error"}[5m]))',
  'sum by (service) (rate(http_requests_total[5m]))',
]
