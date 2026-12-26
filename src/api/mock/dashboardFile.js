import { allContainers } from '@/data/containerRowsMock'
import { widgetQueries } from '@/data/dashboardsMock'
import { metricStore } from '@/data/metricsMock'
import { HOSTS, PROJECTS } from '@/data/mock'
import { findGrafana, fromGrafana } from '@/lib/dashboards/grafana'
import { WIDGET_TYPES, PRESETS, substitute } from '@/lib/dashboards/widgets'
import { joinSteps, splitSteps } from '@/lib/logSteps'
import { LOG_SOURCES } from '@/lib/logStore'
import { parse } from '@/lib/promql/parse'
import { t } from '@/i18n'

// Dashboard file in the demo: read and validated in the browser, not on the hub (there it is internal/service/dashboards/file.go)
export const FORMAT = 'dashboards'
export const VERSION = 1
const MOST_WIDGETS = 60
const FILE_MAX = 1024 * 1024

const FIELDS = {
  file: ['kazami', 'version', 'dashboards'],
  dashboard: ['title', 'description', 'project', 'tags', 'icon', 'color', 'variables', 'widgets'],
  widget: ['id', 'type', 'title', 'description', 'w', 'h', 'data', 'options'],
  data: ['mode', 'preset', 'queries', 'count'],
  variable: ['name', 'label', 'source', 'default', 'labelName', 'match'],
}
const copyOf = (x) => JSON.parse(JSON.stringify(x))

export const fileOf = (list) => ({
  kazami: FORMAT,
  version: VERSION,
  dashboards: list.map((d) => copyOf(Object.fromEntries(FIELDS.dashboard.map((k) => [k, d[k] ?? (k === 'project' ? null : '')])))),
})

/** The reason for refusal, as text, like the hub's */
const refuse = (key, params) => {
  throw Object.assign(new Error(key), { text: t(`dashboards.transfer.refused.${key}`, params) })
}
function known(what, object, title) {
  const field = Object.keys(object ?? {}).find((k) => !FIELDS[what].includes(k))
  if (field) refuse('field', { title, field })
}
function checkFile(file) {
  if (file?.kazami !== FORMAT || !Array.isArray(file.dashboards) || !file.dashboards.length) refuse('other')
  if (file.version > VERSION) refuse('newer', { version: file.version })
  if (JSON.stringify(file).length > FILE_MAX) refuse('big')
  for (const d of file.dashboards) {
    const title = d.title ?? ''
    known('dashboard', d, title)
    if (!String(title).trim()) refuse('wrong', { title, field: 'title' })
    if ((d.widgets ?? []).length > MOST_WIDGETS) refuse('widgets', { title, n: MOST_WIDGETS })
    for (const v of d.variables ?? []) known('variable', v, title)
    for (const w of d.widgets ?? []) {
      known('widget', w, title)
      known('data', w.data, title)
      if (!WIDGET_TYPES.some((x) => x.type === w.type)) refuse('type', { title, widget: w.title, type: w.type })
      const id = w.data?.mode === 'preset' && w.data.preset?.id
      if (id && !PRESETS.some((p) => p.id === id)) refuse('preset', { title, widget: w.title, id })
    }
  }
}

// ——— Names of this organization inside a dashboard ———
const LABELS = { project: 'project', host: 'host', container: 'container', service: 'service', job: 'service', source: 'source' }
const LOG_FIELDS = { project: 'project', host: 'host', name: 'source', container: 'source', service: 'source' }
const MATCHER = /([a-zA-Z_]\w*)(\s*)(=~|=)(\s*)("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')/g
const CONDITION = /(^|\s)(project|host|name|container|service):(=?)((?:"[^"]*"|[^\s",])+(?:,(?:"[^"]*"|[^\s",])+)*)/g
const plain = (v) => !v || v === 'all' || v.includes('$') || ['.*', '.+'].includes(v)
const string = (v) => `"${v.replace(/[\\"]/g, '\\$&')}"`
const literal = (v) => v.replace(/[\\^$.*+?()[\]{}|]/g, '\\$&')

function inExpr(expr, rename) {
  return expr.replace(MATCHER, (all, label, a, op, b, text) => {
    const kind = LABELS[label]
    const value = text.slice(1, -1).replace(/\\(["'\\])/g, '$1')
    if (!kind || plain(value)) return all
    if (op === '=') {
      const now = rename(kind, value)
      return now === value ? all : now === 'all' ? `${label}${a}=~${b}".*"` : `${label}${a}=${b}${string(now)}`
    }
    const parts = /[([]/.test(value) ? [value] : value.split('|')
    const next = parts.map((p) => {
      const was = p.replace(/\\(.)/g, '$1')
      const now = rename(kind, was, p)
      return now === was ? p : now === 'all' ? now : literal(now)
    })
    return next.join('|') === parts.join('|') ? all : `${label}${a}${op}${b}${next.includes('all') ? '".*"' : string(next.join('|'))}`
  })
}

function inSearch(query, rename) {
  const { search, steps } = splitSteps(query)
  const text = search.replace(CONDITION, (all, space, field, op, list) => {
    const was = list.match(/(?:"[^"]*"|[^\s",])+/g).map((v) => v.replaceAll('"', ''))
    const now = was.map((v) => (plain(v) ? v : rename(LOG_FIELDS[field], v)))
    if (now.includes('all') && !was.includes('all')) return space
    return now.join() === was.join() ? all : `${space}${field}:${op}${now.map((v) => (/[\s,]/.test(v) ? `"${v}"` : v)).join(',')}`
  })
  return text === search ? query : joinSteps(text.trim(), steps?.trim())
}

/** Changes names in a copy of a dashboard; rename(kind, name, template) → the new name, the same one or all */
function renamed(dashboard, rename) {
  const d = copyOf(dashboard)
  const one = (object, key, kind, at) => object && !plain(object[key]) && (object[key] = rename(kind, object[key], undefined, at))
  for (const v of d.variables) v.source === 'label' ? (v.match = inExpr(v.match ?? '', (kind, name, pattern) => rename(kind, name, pattern))) : one(v, 'default', v.source)
  for (const [at, w] of d.widgets.entries()) {
    const here = (kind, name, pattern) => rename(kind, name, pattern, at)
    const { mode, preset, queries, count } = w.data
    if (mode === 'preset') (one(preset, 'project', 'project', at), one(preset, 'host', 'host', at))
    if (mode === 'promql') for (const q of queries) q.expr = inExpr(q.expr, here)
    if (mode === 'count') {
      count.query = inSearch(count.query, here)
      for (const [key, kind] of [['project', 'project'], ['host', 'host'], ['name', 'source']]) {
        if (!count[key]) continue
        count[key] = count[key].map((v) => (plain(v) ? v : here(kind, v)))
        if (count[key].includes('all')) delete count[key]
      }
    }
    if (w.type === 'alerts') one(w.options, 'project', 'project', at)
    if (w.type === 'logs' && one(w.options, 'host', 'host', at) === 'all') w.options.host = '' // here "all" is empty
  }
  return d
}

/** A query with the selected values: "all" works only with a pattern comparison */
export const inQuery = (expr, vars) =>
  substitute(expr.replace(/(!?)=(\s*)"\$\{?(\w+)\}?"/g, (all, not, space, name) => (name in vars && (vars[name] ?? 'all') === 'all' ? `${not || '='}~${space}".*"` : all)), vars)

function selectors(node, out = []) {
  if (!node || typeof node !== 'object') return out
  if (node.type === 'sel' && node.name) out.push(node.name)
  for (const v of Object.values(node)) if (typeof v === 'object') selectors(v, out)
  return out
}
const allOf = (d) => ({ window: '5m', range: '1h', ...Object.fromEntries(d.variables.map((v) => [v.name, 'all'])) })
function metricsOf(d) {
  return d.widgets.map((w) => {
    if (!['preset', 'promql'].includes(w.data.mode)) return []
    return widgetQueries(w).flatMap((q) => {
      try {
        return selectors(parse(inQuery(q.expr, allOf(d))))
      } catch {
        return []
      }
    })
  })
}

const uniq = (list) => [...new Set(list)].sort()
const KINDS = ['project', 'host', 'container', 'service', 'source', 'metric']

/** What the hub replies to a trial import: dashboards with replaced names, what is missing and what to choose from */
export function readFile({ file, names = {}, to = [] }, existing, tel) {
  const grafana = findGrafana(file)
  const pages = grafana && fromGrafana(grafana)
  if (pages) file = { kazami: FORMAT, version: VERSION, dashboards: pages.map((x) => x.dashboard) }
  checkFile(file)
  const have = {
    project: PROJECTS.map((p) => p.id),
    host: uniq(HOSTS.map((h) => h.id)),
    container: uniq(allContainers().map((c) => c.name)),
    service: uniq(LOG_SOURCES.filter((s) => s.type === 'service').map((s) => s.name)),
    source: uniq(LOG_SOURCES.map((s) => s.name)),
    metric: HOSTS.length ? metricStore(tel).names() : [],
  }
  const missing = new Map()
  const miss = (kind, name, at) => {
    const key = `${kind}:${name}`
    if (!missing.has(key)) missing.set(key, { kind, name, widgets: new Set() })
    if (at !== undefined) missing.get(key).widgets.add(at)
  }
  const dashboards = file.dashboards.map((raw, i) => {
    const place = to[i] ?? {}
    const d = { description: '', project: null, tags: [], icon: 'dashboard', color: 'navy', variables: [], widgets: [], ...raw }
    const rename = (kind, name, pattern, at) => {
      const found = pattern && pattern !== name ? have[kind].some((x) => new RegExp(`^(?:${pattern})$`).test(x)) : have[kind].includes(name)
      if (!found && !place.skip) miss(kind, name, at === undefined ? undefined : `${i}:${at}`)
      return names[kind]?.[name] || name
    }
    const out = renamed(d, rename)
    let project = d.project && rename('project', d.project)
    if (!have.project.includes(project)) project = null
    if (!place.skip) metricsOf(out).forEach((list, at) => list.forEach((name) => have.metric.includes(name) || miss('metric', name, `${i}:${at}`)))
    const same = existing.find((x) => x.title.trim().toLowerCase() === d.title.trim().toLowerCase())
    return {
      ...out,
      id: '',
      ...(pages && { grafana: pages[i].report }),
      project: place.project === undefined ? project : place.project || null,
      same: same ? { id: same.id, version: 1, project: same.project ?? null, updatedAt: same.updatedAt } : null,
    }
  })
  const list = [...missing.values()].map((m) => ({ ...m, widgets: m.widgets.size })).sort((a, b) => KINDS.indexOf(a.kind) - KINDS.indexOf(b.kind) || a.name.localeCompare(b.name))
  return { dashboards, missing: list, known: Object.fromEntries(list.filter((m) => m.kind !== 'metric').map((m) => [m.kind, have[m.kind]])) }
}
