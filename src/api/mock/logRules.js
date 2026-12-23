import { LOG_SOURCES, scanLogs } from '@/lib/logStore'
import { LEVELS } from '@/lib/logFields'
import { valueText } from '@/lib/alerting'
import { labelNames } from '@/lib/logCount'
import { splitSteps } from '@/lib/logSteps'
import { wordsRegExp } from '@/lib/logwatch'
import { labelString } from '@/lib/promql/format'
import { countLines, linesFor } from './logCounts'

// Log rules in the demo: the hub matches words against lines while it receives them,
// and here the same is computed from existing lines for the last hour.
const LOOK_BACK = 60 * 60000

/** Lines from [from, to] that match the rule, newest first */
export function linesOf(rule, M, from, to, limit) {
  const { words, without, level, type, host, name } = rule.log
  const any = wordsRegExp(words)
  if (!any) return { lines: [], matched: 0 }
  const none = wordsRegExp(without)
  const fits = (list, v) => !list.length || list.includes(v)
  const sources = LOG_SOURCES.filter((s) => (!rule.project || s.project?.id === rule.project) && fits(type, s.type) && fits(host, s.host) && fits(name, s.name))
  return scanLogs(M, { sources, levelMask: LEVELS.map((l) => fits(level, l)), match: (line) => line.msg.search(any) >= 0 && !(none && line.msg.search(none) >= 0), hist: false, from, to, limit })
}

/** Intervals when windowMs collected at least need lines: [start, end, last line] */
function episodes(lines, need, windowMs) {
  const out = []
  for (let i = need - 1; i < lines.length; i++) {
    const from = lines[i].ts
    const to = lines[i - need + 1].ts + windowMs
    if (from >= to) continue
    const last = out.at(-1)
    if (last && from <= last.to) last.to = Math.max(last.to, to)
    else out.push({ from, to, line: lines[i] })
  }
  return out
}

/** Active alerts of the rule and its events */
export function runLogRule(rule, M) {
  const { windowMs } = rule.log
  const by = new Map()
  for (const l of linesOf(rule, M, Math.max(M.start, M.end - LOOK_BACK), M.end, Infinity).lines.reverse()) by.set(l.src, [...(by.get(l.src) ?? []), l])
  const instances = []
  const events = []
  for (const [src, lines] of by) {
    const base = { ...(src.host && { host: src.host }), ...(src.type === 'container' && { container: src.name }), ...(src.type === 'service' && { service: src.name }), ...(src.project && { project: src.project.id }) }
    const labels = { ...base, ...Object.fromEntries(rule.labels.map((l) => [l.key, l.value])), alertname: rule.name, severity: rule.severity }
    const key = `${rule.id}:${labelString(base)}`
    const common = { ruleId: rule.id, key, labels }
    for (const e of episodes(lines, Math.max(1, Number(rule.threshold) || 1), windowMs)) {
      const { line } = e
      events.push({ ...common, ts: e.from, type: 'fired', comment: line.msg })
      if (e.to < M.end) {
        events.push({ ...common, ts: e.to, type: 'resolved' })
        continue
      }
      const value = lines.filter((l) => l.ts > M.end - windowMs).length
      instances.push({
        ...common, value, valueText: String(value), state: 'firing', since: e.from, firedAt: e.from,
        line: { id: line.id, time: new Date(line.ts).toISOString(), level: line.level, type: src.type, host: src.host ?? '', name: src.name, project: src.project?.id ?? '', text: line.msg },
      })
    }
  }
  return { instances, events, query: [], unit: 'none', error: null }
}

const HOLDS = { '>': (v, x) => v > x, '>=': (v, x) => v >= x, '<': (v, x) => v < x, '<=': (v, x) => v <= x, '==': (v, x) => v === x, '!=': (v, x) => v !== x }

/** A rule's count over windowMs segments that follow one another up to the end: { times, unit, rows: [{ labels, values }] } */
export function countWindows(rule, M, span = LOOK_BACK) {
  const { level, type, host, name, windowMs } = rule.log
  const n = Math.max(2, Math.floor(Math.min(span, M.end - M.start) / windowMs))
  const start = M.end - n * windowMs
  const { steps } = splitSteps(rule.query)
  const bins = Array.from({ length: n }, () => [])
  for (const l of linesFor(M, { query: rule.query, level, type, host, name, project: rule.project ? [rule.project] : [] }, start, M.end)) bins[Math.min(n - 1, Math.floor((l.ts - start) / windowMs))]?.push(l)
  const out = { times: bins.map((_, i) => start + (i + 1) * windowMs), unit: 'none', rows: [] }
  const rows = new Map()
  bins.forEach((lines, i) => {
    const found = countLines(lines, steps ?? '', start, start + windowMs)
    const [{ fn, unit }] = found.functions
    if (unit !== 'none') out.unit = unit
    const names = labelNames(found.by)
    const zero = fn === 'count' || fn === 'uniq' ? 0 : null
    if (!found.by.length && !found.groups.length) found.groups.push({ by: [], values: [[zero]] })
    for (const g of found.groups) {
      const key = JSON.stringify(g.by)
      if (!rows.has(key)) rows.set(key, { labels: Object.fromEntries(names.map((k, j) => [k, g.by[j]])), values: bins.map(() => zero) })
      rows.get(key).values[i] = g.values[0][0]
    }
  })
  out.rows = [...rows.values()]
  return out
}

/** Alerts and events of a counting rule, in the same form as for metric rules */
export function runCountRule(rule, M, span) {
  const out = { instances: [], events: [], query: [], times: [], unit: 'none', error: null }
  let found
  try {
    found = countWindows(rule, M, span)
  } catch (e) {
    if (!e.text) throw e
    return { ...out, error: e.text }
  }
  const { times, unit, rows } = found
  const limit = Number(rule.threshold) || 0
  for (const { labels: base, values } of rows) {
    const labels = { ...(rule.project && { project: rule.project }), ...base, ...Object.fromEntries((rule.labels ?? []).map((l) => [l.key, l.value])), alertname: rule.name, severity: rule.severity }
    const key = `${rule.id}:${labelString(base)}`
    const common = { ruleId: rule.id, key, labels }
    let since = null
    let fired = false
    values.forEach((v, i) => {
      if (v != null && HOLDS[rule.op]?.(v, limit)) {
        since ??= times[i]
        if (!fired && times[i] - since >= (rule.for ?? 0)) {
          fired = true
          out.events.push({ ...common, ts: times[i], type: 'fired' })
        }
        return
      }
      if (fired) out.events.push({ ...common, ts: times[i], type: 'resolved' })
      since = null
      fired = false
    })
    const value = values.at(-1)
    if (since != null) out.instances.push({ ...common, value, valueText: valueText(value, unit), state: fired ? 'firing' : 'pending', since, firedAt: since + (rule.for ?? 0) })
  }
  return { ...out, query: rows, times, unit }
}
