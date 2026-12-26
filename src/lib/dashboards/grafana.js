// Grafana dashboards → Kazami dashboards. Only the demo needs this: the real import is parsed by the hub
// (internal/service/dashboards/grafana*.go). So that they do not diverge, both sides are checked on the same
// files: node tools/grafana-check.mjs.

const TITLE_MAX = 120
const TEXT_MAX = 300
const TAG_MAX = 30
const MOST = { widgets: 60, tags: 10, variables: 8, queries: 10, query: 10_000, text: 2500 }

const isObject = (v) => !!v && typeof v === 'object' && !Array.isArray(v)
const list = (v) => (Array.isArray(v) ? v : [])
const str = (v) => (typeof v === 'string' ? v : typeof v === 'number' ? String(v) : '')
const num = (v) => {
  if (typeof v === 'number') return v
  if (typeof v !== 'string') return null
  const text = v.trim().replace(/px$/, '')
  return /^[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$/i.test(text) ? Number(text) : null
}
const or = (v, other) => num(v) ?? other
const clean = (text) => text.split(/[\s\p{Cc}]+/u).filter(Boolean).join(' ')
const cut = (text, most) => ([...text].length > most ? `${[...text].slice(0, most - 1).join('').trim()}…` : text)
const tidy = (x) => Math.round(x * 1e6) / 1e6

/** A Grafana dashboard in a file — on its own, in its API response or as a resource; null — it is not one */
export function findGrafana(root) {
  if (!isObject(root) || root.kazami != null) return null
  for (const d of [root, root.spec, root.dashboard, root.dashboard?.spec]) {
    if (isObject(d?.elements) && isObject(d.layout)) return classic(d)
    if (list(d?.panels).length || list(d?.rows).length) return structuredClone(d)
  }
  return null
}

// ——— V2 layout: panels are stored apart from their places. Convert to the usual one ———
function classic(d) {
  const variables = list(d.variables).map(({ kind, spec = {} }) => {
    const type = str(kind).replace(/Variable$/, '').toLowerCase()
    const { name, label, multi, includeAll, current, regex, definition } = spec
    const q = spec.query?.spec
    const query = type === 'datasource' ? spec.pluginId : type === 'query' ? str(q?.query) || str(q?.__legacyStringValue) || str(definition) : spec.query
    return { type: type === 'text' ? 'textbox' : type, query, name, label, multi, includeAll, current, regex, definition }
  })
  const panels = []
  let y = 0
  const panel = (item, x, top, w, h) => {
    const one = d.elements[item.spec?.element?.name] ?? {}
    const spec = one.spec ?? {}
    const out = { title: str(spec.title), description: str(spec.description), gridPos: { x, y: top, w, h }, repeat: item.spec?.repeat?.value }
    panels.push(out)
    if (one.kind === 'LibraryPanel') return void (out.libraryPanel = spec.libraryPanel)
    const viz = spec.vizConfig ?? {}
    const data = spec.data?.spec ?? {}
    out.type = str(viz.group) || str(viz.kind)
    out.options = viz.spec?.options
    out.fieldConfig = viz.spec?.fieldConfig
    out.timeFrom = data.queryOptions?.timeFrom
    out.timeShift = data.queryOptions?.timeShift
    out.targets = list(data.queries).map(({ spec: s = {} }) => {
      const plugin = str(s.query?.group) || str(s.query?.kind)
      return { refId: s.refId, hide: s.hidden, datasource: { type: plugin === 'DataQuery' ? '' : plugin, uid: s.query?.datasource?.name }, expr: s.query?.spec?.expr, legendFormat: s.query?.spec?.legendFormat }
    })
    out.transformations = list(data.transformations).map((x) => ({ id: str(x.group) || str(x.spec?.id) || str(x.kind), disabled: x.spec?.disabled }))
  }
  const group = (one, above, shown) => {
    const spec = one.spec ?? {}
    let title = shown ? str(spec.title) : ''
    if (above && title) title = `${above} · ${title}`
    title ||= above
    if (!['RowsLayout', 'TabsLayout'].includes(spec.layout?.kind)) {
      panels.push({ type: 'row', title, repeat: spec.repeat?.value, gridPos: { x: 0, y, w: 24, h: 1 } })
      y++
    }
    add(spec.layout, title)
  }
  const add = (layout, title) => {
    const spec = layout?.spec ?? {}
    if (layout?.kind === 'RowsLayout') return list(spec.rows).forEach((r) => group(r, title, r.spec?.hideHeader !== true))
    if (layout?.kind === 'TabsLayout') return list(spec.tabs).forEach((x) => group(x, title, true))
    if (layout?.kind === 'AutoGridLayout') {
      const most = Math.trunc(Math.min(24, Math.max(1, or(spec.maxColumnCount, 3))))
      const w = Math.floor(24 / most)
      const h = { short: 5, tall: 14 }[spec.rowHeightMode] ?? 9
      list(spec.items).forEach((item, i) => panel(item, (i % most) * w, y + Math.floor(i / most) * h, w, h))
      y += Math.ceil(list(spec.items).length / most) * h
      return
    }
    let bottom = y
    const first = Math.min(...list(spec.items).map((item) => or(item.spec?.y, 0))) // can be both above and below zero
    for (const item of list(spec.items)) {
      const s = item.spec ?? {}
      const top = y + or(s.y, 0) - first
      const h = or(s.height, 8)
      panel(item, or(s.x, 0), top, or(s.width, 12), h)
      bottom = Math.max(bottom, top + h)
    }
    y = bottom
  }
  add(d.layout, '')
  return {
    title: str(d.title), description: str(d.description), tags: d.tags, links: d.links, panels,
    templating: { list: variables }, annotations: { list: list(d.annotations).map((a) => ({ builtIn: a.spec?.builtIn })) },
  }
}

// ——— Variables ———
const LABEL_VALUES = /^\s*label_values\(\s*(?:(.+),)?\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\)\s*$/s
const QUERY_RESULT = /^\s*query_result\(\s*(.+?)\s*\)\s*$/s
const CAPTURED = /([a-zA-Z_][a-zA-Z0-9_]*)=\\?"\(/
const SELECTOR = /^[a-zA-Z_:][a-zA-Z0-9_:]*\s*(\{[^{}]*\})?$|^\{[^{}]+\}$/
const USE = /\$\{(\w+)(?:\.[^:}]+)?(?::[^}]*)?\}|\[\[(\w+)(?::\w+)?\]\]|\$(\w+)/g
const oneUse = (text) => {
  const m = [...text.matchAll(USE)][0]
  return m && { text: m[0], name: m[1] ?? m[2] ?? m[3] }
}
const use = (name, glued) => (glued ? `\${${name}}` : `$${name}`)
const uses = (text, fn) => text.replace(USE, (all, a, b, c, at) => fn(a ?? b ?? c, /\w/.test(text[at + all.length] ?? '')) ?? all)

class Reader {
  constructor(d) {
    this.inputs = Object.fromEntries(list(d.__inputs).map((x) => [str(x.name), x]))
    this.library = d.__elements ?? {}
    Object.assign(this, { names: {}, values: {}, sources: {}, used: new Set(), hidden: new Set(), notes: [] })
  }

  note(code, name = '', text = '') {
    this.notes.push({ code, name, text })
  }

  variables(all) {
    const out = []
    for (const v of all) {
      const name = str(v.name)
      if (!name) continue
      const current = this.constant(v.current?.value)
      if (v.type === 'datasource') {
        this.sources[name] = str(v.query)
      } else if (v.type === 'interval') {
        this.names[name] = 'window'
        this.note('interval', name)
      } else if (['constant', 'textbox', 'custom'].includes(v.type)) {
        let value = current || this.constant(v.query)
        if (v.type === 'custom' && !current) {
          const first = str(v.query).split(',')[0]
          const at = first.indexOf(' : ')
          value = v.includeAll === true ? 'all' : (at < 0 ? first : first.slice(at + 3)).trim()
        }
        this.values[name] = value
        if (v.type === 'constant') this.hidden.add(name)
        this.note('fixed', name, value)
      } else {
        const one = v.type === 'query' && out.length < MOST.variables ? this.labelValues(v) : null
        if (!one) {
          this.values[name] = 'all'
          this.note('dropped', name)
          continue
        }
        out.push(one)
        this.names[name] = one.name
        const re = str(v.regex).replace(/^\/+|\/+$/g, '')
        if (re && re !== '.*' && !QUERY_RESULT.test(queryOf(v))) this.note('filter', name)
        if (v.multi === true) this.note('multi', name)
      }
    }
    return out
  }

  constant(v) {
    if (Array.isArray(v) && v.length > 1) return 'all'
    const text = str(Array.isArray(v) ? v[0] : v)
    if (text === '$__all') return 'all'
    const found = oneUse(text)
    return found?.text === text && this.inputs[found.name] ? str(this.inputs[found.name].value) : text
  }

  labelValues(v) {
    let match = ''
    let label = ''
    const plain = LABEL_VALUES.exec(queryOf(v))
    const result = QUERY_RESULT.exec(queryOf(v))
    if (plain) [match, label] = [(plain[1] ?? '').trim(), plain[2]]
    else if (result) [match, label] = [result[1], CAPTURED.exec(str(v.regex))?.[1] ?? '']
    match = this.query(match)
    if (!label || (match && !SELECTOR.test(match)) || match.length > MOST.query) return null
    let name = str(v.name).replace(/\W/g, '_').slice(0, 28)
    if (name === 'window' || name === 'range' || /^\d/.test(name)) name = `v_${name}`
    const now = this.constant(v.current?.value)
    const one = { name, label: cut(clean(str(v.label)), TITLE_MAX), source: 'label', default: v.includeAll === true && (!now || now === 'all') ? 'all' : '', labelName: label }
    return match ? { ...one, match } : one
  }

  query(text) {
    const now = uses(text, (name, glued) => {
      if (name in this.names) return use(this.names[name], glued)
      if (['__interval', '__rate_interval'].includes(name) || name.startsWith('__auto_interval')) return use('window', glued)
      if (['__interval_ms', '__rate_interval_ms'].includes(name)) return '($window * 1000)'
      if (['__range', '__range_s'].includes(name)) return use('range', glued)
      if (name === '__range_ms') return '($range * 1000)'
      this.used.add(name)
      return name in this.values ? use(name, glued) : undefined
    })
    // "All" works only with pattern matching
    const loose = now.replace(/(!?)=(\s*)"\$\{?(\w+)\}?"/g, (all, not, space, name) => (this.values[name] === 'all' ? `${not || '='}~".*"` : all))
    return uses(loose, (name) => (name in this.values ? (this.values[name] === 'all' ? '.*' : this.values[name]) : undefined))
  }

  words(text) {
    return clean(uses(text, (name, glued) => {
      if (this.names[name] && this.names[name] !== 'window') return use(this.names[name], glued)
      this.used.add(name)
      if (name in this.values) return this.values[name] === 'all' ? '*' : this.values[name]
      return name.startsWith('__') ? '' : undefined
    }))
  }

  // ——— Panels ———
  sections(d) {
    const all = [{ title: '', panels: [] }]
    let y = 0
    const titles = list(d.rows).some((r) => r.showTitle === true || r.collapse === true || str(r.repeat)) // all or none
    for (const row of list(d.rows)) {
      const s = { title: titles ? str(row.title) : '', panels: [] }
      this.repeated(row)
      let x = 0
      let high = 0
      for (const p of list(row.panels)) {
        const w = or(p.span, 12) * 2
        const h = or(p.height ?? row.height, 250) / 38
        if (x + w > 24) [x, y, high] = [0, y + high, 0]
        s.panels.push({ ...p, gridPos: { x, y, w, h } })
        x += w
        high = Math.max(high, h)
      }
      y += high
      all.push(s)
    }
    for (const p of placed(list(d.panels))) {
      if (p.type === 'row') {
        this.repeated(p)
        all.push({ title: str(p.title), panels: placed(list(p.panels)) })
      } else all.at(-1).panels.push(p)
    }
    return all.map((s) => {
      const parts = s.panels.filter((p) => p.repeatPanelId == null).map((p) => {
        const at = p.gridPos ?? {}
        return { ...this.panel(p), x: or(at.x, 0), y: or(at.y, 0), w: or(at.w, 12), h: or(at.h, 8) }
      })
      arrange(parts.filter((p) => p.widget))
      const title = cut(this.words(s.title), TITLE_MAX)
      if (title && parts.some((p) => p.widget)) parts.unshift({ widget: { type: 'heading', title, description: '', w: 12, h: 1, data: { mode: 'text' }, options: {} } })
      return parts
    }).filter((s) => s.length)
  }

  repeated(row) {
    if (str(row.repeat)) this.note('repeat', row.repeat)
  }

  panel(p) {
    const uid = str(p.libraryPanel?.uid)
    if (uid) {
      const model = this.library[uid]?.model
      if (!model && !p.type) return { panel: { title: str(p.title) || str(p.libraryPanel.name), type: 'library-panel', widget: '', result: 'none', notes: [{ code: 'library', name: '', text: '' }] } }
      if (model) p = model
    }
    p = original(p)
    const kind = str(p.type)
    const report = { title: cut(this.words(str(p.title)), TITLE_MAX), type: kind, widget: '', result: 'none', notes: [] }
    const note = (code, name = '', text = '') => {
      if (!report.notes.some((n) => n.code === code && n.name === name && n.text === text)) report.notes.push({ code, name, text })
    }
    let type = PANELS[kind]
    if (kind === 'singlestat' && p.gauge?.show === true) type = 'gauge'
    if (kind === 'graph' && p.xaxis?.mode === 'series') type = 'bargauge'
    if (kind === 'graph' && p.xaxis?.mode === 'histogram') type = undefined
    if (!type) {
      note('type', kind)
      return { panel: report }
    }
    const widget = { type, title: report.title, description: cut(this.words(str(p.description)), TEXT_MAX), w: 0, h: 0 }
    if (type === 'text') {
      const { text, plain } = markdown(str(p.options?.content) || str(p.content))
      if (plain) note('html')
      const lines = text.split('\n').map((line) => ' '.repeat(line.length - line.replace(/^ +/, '').length) + this.words(line))
      const now = cut(lines.join('\n').trim(), MOST.text)
      if (!now) return { panel: report }
      Object.assign(widget, { data: { mode: 'text' }, options: { text: now } })
    } else if (!this.metrics(p, widget, note)) return { panel: report }
    if (str(p.repeat)) note('repeat', p.repeat)
    if (str(p.timeFrom) || str(p.timeShift)) note('period', str(p.timeFrom) || str(p.timeShift))
    if (isObject(p.alert)) note('alert')
    report.title = widget.title
    report.result = report.notes.length ? 'partial' : 'full'
    return { widget, panel: report }
  }

  source(ds) {
    let text = str(ds)
    if (isObject(ds)) {
      const kind = str(ds.type)
      if (kind && kind !== 'datasource' && !kind.startsWith('$')) return kind
      text = str(ds.uid)
    }
    if (text === '__expr__') return text
    if (['-- Dashboard --', '-- Grafana --', 'grafana'].includes(text)) return 'grafana'
    const found = oneUse(text)
    if (found) return str(this.inputs[found.name]?.pluginId) || (this.sources[found.name] ?? '')
    return text.startsWith('${') ? str(this.inputs[text.replace(/^[${}]+|[${}]+$/g, '')]?.pluginId) : ''
  }

  metrics(p, widget, note) {
    const field = p.fieldConfig?.defaults ?? {}
    let unit = str(field.unit) || str(p.format)
    if (list(p.yaxes).length) unit = str(p.yaxes[0].format)
    else for (const s of list(p.styles)) if (s.type === 'number') unit ||= str(s.unit)
    const known = UNITS[unit]
    if (!known) note('unit', unit)
    const u = known ?? UNITS.none
    if (u.bits) note('bits')

    const queries = []
    let more = 0
    let foreign = false
    for (const target of list(p.targets)) {
      if (target.hide === true) continue
      const plugin = this.source(target.datasource) || this.source(p.datasource)
      const expr = str(target.expr).trim()
      if (plugin === '__expr__') note('math')
      else if (!isPromql(plugin)) {
        note('source', plugin)
        foreign = true
      }
      else if (!expr) continue
      else if (queries.length === MOST.queries) more++
      else {
        const now = this.query(expr)
        if (now.length > MOST.query - 100) note('query', str(target.refId) || 'A')
        else queries.push({ expr: scaled(now, u), legend: cut(this.words(target.legendFormat === '__auto' ? '' : str(target.legendFormat)), TEXT_MAX) })
      }
    }
    if (!queries.length) {
      if (!foreign) note('empty')
      return false
    }
    if (more) note('queries', String(MOST.queries), String(more))
    if (queries.length === 1 && !queries[0].legend && !str(field.displayName).includes('${__')) queries[0].legend = cut(this.words(str(field.displayName)), TEXT_MAX)
    // For a number without a title, the name is here
    if (!widget.title && queries.length === 1 && !queries[0].legend.includes('{{')) widget.title = cut(queries[0].legend, TITLE_MAX)
    widget.data = { mode: 'promql', queries }
    widget.options = this.look(p, widget.type, u, note)
    return true
  }

  look(p, type, u, note) {
    const field = p.fieldConfig?.defaults ?? {}
    const custom = field.custom ?? {}
    const decimals = num(field.decimals ?? p.decimals)
    const o = { unit: u.name, decimals: decimals != null && decimals >= 0 && decimals <= 6 ? Math.round(decimals) : '' }
    const value = (...places) => {
      const found = places.map(num).find((x) => x != null)
      return found == null ? '' : tidy((found * u.mul) / u.div)
    }
    if (type === 'timeseries') {
      const stack = custom.stacking?.mode
      const fill = Math.max(or(custom.fillOpacity, 0), 10 * or(p.fill, 0))
      o.style = custom.drawStyle === 'bars' || p.bars === true ? 'bars' : stack === 'normal' || stack === 'percent' || p.stack === true ? 'stacked' : fill >= 30 ? 'area' : 'line'
      o.color = null
      o.legend = p.options?.legend?.showLegend !== false && p.options?.legend?.displayMode !== 'hidden' && p.legend?.show !== false
    } else {
      const how = str(list(p.options?.reduceOptions?.calcs)[0]) || str(p.valueName)
      o.reducer = REDUCERS[how] ?? 'last'
      if (how && !REDUCERS[how]) note('reducer', how)
    }
    if (type === 'stat') Object.assign(o, { sparkline: p.options?.graphMode === 'area' || p.sparkline?.show === true, color: null })
    if (type === 'gauge') Object.assign(o, { min: value(field.min, p.gauge?.minValue), max: value(field.max, p.gauge?.maxValue) })
    if (type === 'bargauge') Object.assign(o, { limit: 20, sort: 'desc', color: null })
    if (type === 'table') Object.assign(o, { sparkline: false, limit: 50 })
    if (type === 'pie') o.limit = 8
    else {
      const { ok, ...limits } = thresholds(p, type, u)
      o.thresholds = limits
      if (!ok) note('thresholds')
    }

    const changes = list(p.transformations).filter((x) => x.disabled !== true).map((x) => str(x.id))
    if (changes.length) note('transform', changes.filter((x, i) => x !== changes[i - 1]).join(', '))
    const own = ['unit', 'displayName', 'custom.transform', 'min', 'max', 'thresholds', 'mappings', 'decimals']
    if (list(p.fieldConfig?.overrides).some((x) => list(x.properties).some((y) => own.includes(y.id)))) note('overrides')
    if (list(p.seriesOverrides).some((x) => x.transform != null || or(x.yaxis, 1) !== 1)) note('overrides')
    const nothing = (x) => str(x.value) === 'null' || str(x.from) === 'null' || str(x.options?.match).startsWith('null') // "N/A" when there is no data
    if ([...list(field.mappings), ...list(p.valueMaps), ...list(p.rangeMaps)].some((x) => !nothing(x))) note('mapping')
    return o
  }
}

// An old-style panel — as it was before Grafana made a new one from it
function original(p) {
  const was = p.options?.__angularMigration
  const type = str(was?.autoMigrateFrom) || str(p.autoMigrateFrom)
  return type ? { ...p, ...was?.originalOptions, type } : p
}

const queryOf = (v) => (isObject(v.query) ? str(v.query.query) : str(v.query) || str(v.definition))
const placed = (panels) => [...panels].sort((a, b) => or(a.gridPos?.y, 0) - or(b.gridPos?.y, 0) || or(a.gridPos?.x, 0) - or(b.gridPos?.x, 0))
const isPromql = (plugin) => !plugin || plugin.includes('prometheus') || (plugin.startsWith('victoriametrics') && !plugin.includes('logs'))

const PANELS = {
  timeseries: 'timeseries', graph: 'timeseries', stat: 'stat', singlestat: 'stat', gauge: 'gauge', bargauge: 'bargauge',
  piechart: 'pie', 'grafana-piechart-panel': 'pie', table: 'table', 'table-old': 'table',
  'state-timeline': 'statusgrid', 'status-history': 'statusgrid', text: 'text',
}
const REDUCERS = { last: 'last', lastNotNull: 'last', current: 'last', mean: 'avg', avg: 'avg', max: 'max', min: 'min' }

function markdown(raw) {
  const was = raw.replace(/!\[[^\]]*\]\([^)]*\)/g, '')
  const text = was
    .replace(/<script.*?<\/script\s*>|<style.*?<\/style\s*>|<!--.*?-->/gis, '')
    .replace(/<(?:br|\/p|\/div|\/li|\/h[1-6]|\/tr)\b[^>]*>/gi, '\n')
    .replace(/<\/?[a-zA-Z][^>]*>/g, '')
  const named = { amp: '&', lt: '<', gt: '>', quot: '"', nbsp: '\u00a0' }
  return {
    plain: text !== was,
    text: text
      .replace(/&(?:#(\d+)|(amp|lt|gt|quot|nbsp));/g, (_, code, name) => (code ? String.fromCodePoint(Number(code)) : named[name]))
      .replace(/\[([^\]]+)\]\(([^)\s]+)[^)]*\)/g, (_, label, link) => (label === link ? label : `${label} (${link})`))
      .replace(/\n\s*\n\s*(?:\n\s*)+/g, '\n\n'),
  }
}

// ——— Units: ours and how to get to it ———
const UNITS = { '': { name: 'auto', mul: 1, div: 1 }, percentunit: { name: 'percent', mul: 100, div: 1 } }
const add = (name, mul, div, bits, names) => names.split(' ').forEach((x) => (UNITS[x] = { name, mul, div, bits }))
add('none', 1, 1, false, 'none short sishort string locale bool')
add('percent', 1, 1, false, 'percent humidity')
add('celsius', 1, 1, false, 'celsius')
add('bytes', 1, 1, false, 'bytes decbytes')
add('bytes', 1, 8, true, 'bits decbits')
add('bytes_rate', 1, 1, false, 'Bps binBps')
add('bytes_rate', 1, 8, true, 'bps binbps')
for (const [i, k] of ['k', 'm', 'g', 't'].entries()) {
  const [two, ten, big] = [1024 ** (i + 1), 1000 ** (i + 1), k.toUpperCase()]
  add('bytes', two, 1, false, `${k}bytes`)
  add('bytes', ten, 1, false, `dec${k}bytes`)
  add('bytes_rate', two, 1, false, `${big}iBs`)
  add('bytes_rate', ten, 1, false, `${big}Bs`)
  add('bytes_rate', two / 8, 1, true, `${big}ibits`)
  add('bytes_rate', ten / 8, 1, true, `${big}bits`)
}
add('seconds', 1, 1, false, 's dtdurations dthms clocks')
add('seconds', 1, 1e3, false, 'ms dtdurationms clockms')
add('seconds', 1, 1e6, false, 'µs')
add('seconds', 1, 1e9, false, 'ns')
add('seconds', 60, 1, false, 'm')
add('seconds', 3600, 1, false, 'h')
add('seconds', 86400, 1, false, 'd')
add('per_sec', 1, 1, false, 'ops reqps rps wps iops pps eps cps mps recps rowsps')

function scaled(expr, u) {
  if (u.mul === u.div) return expr
  const inside = expr.includes('#') ? `${expr}\n` : expr
  return u.mul !== 1 ? `(${inside}) * ${u.mul}` : `(${inside}) / ${u.div}`
}

// ——— Thresholds: color → how bad it is ———
function severity(color) {
  color = color.toLowerCase()
  if (color.includes('red')) return 2
  if (color.includes('orange') || color.includes('yellow')) return 1
  let c = [0, 0, 0]
  const code = /^#([0-9a-f]{6})/.exec(color)?.[1]
  if (code) c = [0, 2, 4].map((i) => Number.parseInt(code.slice(i, i + 2), 16))
  else if (color.startsWith('rgb') && (color.match(/[0-9.]+/g) ?? []).length >= 3) c = color.match(/[0-9.]+/g).slice(0, 3).map(Number)
  const top = Math.max(...c)
  const low = Math.min(...c)
  if (top - low < 40 || c[0] < top) return 0
  const hue = (60 * (c[1] - c[2])) / (top - low)
  return hue < 20 && hue > -30 ? 2 : hue >= 20 && hue < 65 ? 1 : 0
}

function thresholds(p, type, u) {
  const out = { warn: '', crit: '', mode: 'above', ok: true }
  const scale = (x) => tidy((x * u.mul) / u.div)
  const field = p.fieldConfig?.defaults ?? {}
  let steps = []
  if (type === 'timeseries' && list(p.thresholds).length) {
    for (const x of p.thresholds) {
      const key = { critical: 'crit', warning: 'warn' }[x.colorMode]
      if (!key || num(x.value) == null) continue
      out[key] = scale(num(x.value))
      if (x.op === 'lt') out.mode = 'below'
    }
    return out
  }
  if (typeof p.thresholds === 'string') {
    const colors = list(p.colors)
    if (p.thresholds && colors.length && (p.colorValue === true || p.colorBackground === true || p.gauge?.show === true)) {
      steps = [{ at: 0, level: severity(str(colors[0])) }]
      p.thresholds.split(',').forEach((x, i) => num(x) != null && i + 1 < colors.length && steps.push({ at: num(x), level: severity(str(colors[i + 1])) }))
    }
  } else {
    const how = str(field.custom?.thresholdsStyle?.mode)
    if ((type === 'timeseries' && (!how || how === 'off')) || p.options?.colorMode === 'none') return out
    for (const [i, s] of list(field.thresholds?.steps).entries()) {
      if (i > 0 && num(s.value) == null) continue
      let at = or(s.value, 0)
      if (field.thresholds.mode === 'percentage') {
        const low = or(field.min, 0)
        const top = num(field.max) ?? (u.name === 'percent' ? 100 / u.mul : null)
        if (top == null) return { ...out, ok: false }
        at = low + (at * (top - low)) / 100
      }
      steps.push({ at, level: severity(str(s.color)) })
    }
  }
  if (steps.length < 2) return out
  const up = steps.every((s, i) => !i || s.level >= steps[i - 1].level)
  const down = steps.every((s, i) => !i || s.level <= steps[i - 1].level)
  if (up === down) return { ...out, ok: up }
  if (up) {
    for (const s of steps.slice(1)) {
      const key = ['', 'warn', 'crit'][s.level]
      if (key && s.level > steps[0].level && out[key] === '') out[key] = scale(s.at)
    }
    return { ...out, ok: steps[0].level === 0 }
  }
  out.mode = 'below'
  for (const [key, level] of [['warn', 1], ['crit', 2]]) {
    if (!steps.some((s) => s.level === level)) continue
    const next = steps.find((s) => s.level < level)
    if (!next) return { ...out, ok: false }
    let at = (next.at * u.mul) / u.div
    if (Number.isInteger(at) && at > 0 && at <= 10 && ['none', 'auto'].includes(u.name)) at-- // "less than" → "no more than"
    out[key] = tidy(at)
  }
  return out
}

// ——— Grid: a widget has no coordinates, so each strip of panels takes the full width ———
const wide = (w) => !['stat', 'gauge', 'pie'].includes(w.type)
const side = (n) => Math.min(12, Math.max(2, n))

function arrange(parts) {
  let band = []
  let bottom = 0
  for (const p of parts) {
    if (band.length && p.y >= bottom) {
      arrangeBand(band)
      band = []
      bottom = 0
    }
    p.widget.w = side(Math.round((p.x + p.w) / 2) - Math.round(p.x / 2))
    band.push(p)
    bottom = Math.max(bottom, p.y + p.h)
  }
  if (band.length) arrangeBand(band)
}

function arrangeBand(band) {
  const all = band.map((p) => p.widget)
  // Round the edges, not the height: two numbers one above the other stay level with the chart next to them
  const line = (y) => Math.round(((y - band[0].y) * 38) / 84)
  for (const p of band) p.widget.h = side(line(p.y + p.h) - line(p.y))
  if (band.every((p) => p.y === band[0].y && p.widget.h === band[0].widget.h)) return fill(all)
  if (all.length <= MOST.widgets && tiles(all)) return
  level(all.filter((w) => w.type === 'stat'))
  level(all.filter((w) => ['gauge', 'pie'].includes(w.type)))
  let rest = []
  let sum = 0
  for (const w of all.filter(wide)) {
    if (sum + w.w > 12) {
      level(rest)
      rest = []
      sum = 0
    }
    rest.push(w)
    sum += w.w
  }
  level(rest)
}

function level(row) {
  const high = Math.max(...row.map((w) => w.h))
  for (const w of row) w.h = high
  if (row.length) fill(row)
}

function fill(row) {
  const sum = () => row.reduce((n, w) => n + w.w, 0)
  if (row.length > 6) {
    let from = 0
    for (let rows = Math.ceil(row.length / 6); rows > 0; rows--) {
      const some = row.slice(from, from + Math.ceil((row.length - from) / rows))
      for (const w of some) w.w = Math.floor(12 / some.length)
      fill(some)
      from += some.length
    }
    return
  }
  while (sum() > 12) row.reduce((a, b) => (b.w > a.w ? b : a)).w--
  const grow = row.some(wide) ? row.filter(wide) : row
  if (row.length === 1 && !wide(row[0])) return
  while (sum() < 12) grow.reduce((a, b) => (b.w < a.w ? b : a)).w++
}

function tiles(widgets) {
  const rows = []
  const cells = (y, x, w) => Array.from({ length: w.h * w.w }, (_, i) => [y + Math.floor(i / w.w), x + (i % w.w)])
  for (const w of widgets) {
    place: for (let y = 0; ; y++) {
      for (let x = 0; x + w.w <= 12; x++) {
        const mine = cells(y, x, w)
        if (mine.some(([i, k]) => rows[i]?.[k])) continue
        for (const [i, k] of mine) (rows[i] ??= Array(12).fill(false))[k] = true
        break place
      }
    }
  }
  return rows.every((r) => r.every(Boolean))
}

// ——— The whole dashboard ———
function divide(sections) {
  const count = (parts) => parts.filter((p) => p.widget).length
  const pages = [[]]
  let have = 0
  for (const s of sections.flatMap((x) => (count(x) <= MOST.widgets ? [x] : x.map((p) => [p])))) {
    const n = count(s)
    if (have && have + n > MOST.widgets) {
      pages.push([])
      have = 0
    }
    pages.at(-1).push(...s)
    have += n
  }
  return pages
}

/** A Grafana dashboard (from findGrafana) → one or several of ours and a report on each panel */
export function fromGrafana(d) {
  const g = new Reader(d)
  const variables = g.variables(list(d.templating?.list))
  const sections = g.sections(d)
  g.notes = g.notes.filter((n) => !(n.code === 'fixed' && g.hidden.has(n.name) && !g.used.has(n.name)))
  const annotations = list(d.annotations?.list).filter((a) => !a.builtIn).length
  if (annotations) g.note('annotations', '', String(annotations))
  if (list(d.links).length) g.note('links', '', String(d.links.length))

  const tags = [...new Set(list(d.tags).map((x) => cut(clean(str(x)).toLowerCase(), TAG_MAX)).filter(Boolean))].slice(0, MOST.tags)
  const title = clean(str(d.title)) || 'Grafana'
  const pages = divide(sections)
  return pages.map((page, i) => {
    const end = pages.length > 1 ? ` (${i + 1}/${pages.length})` : ''
    const widgets = []
    const panels = []
    for (const { widget, panel } of page) {
      if (widget) widgets.push({ id: `w${widgets.length + 1}`, ...widget })
      if (panel) panels.push({ ...panel, widget: widget ? widgets.at(-1).id : '' })
    }
    return {
      dashboard: { title: cut(title, TITLE_MAX - end.length) + end, description: cut(clean(str(d.description)), TEXT_MAX), project: null, tags, icon: 'dashboard', color: 'navy', variables, widgets },
      report: { panels, notes: [...(end ? [{ code: 'parts', name: '', text: String(pages.length) }] : []), ...g.notes] },
    }
  })
}
