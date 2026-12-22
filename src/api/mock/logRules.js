import { LOG_SOURCES, scanLogs } from '@/lib/logStore'
import { LEVELS } from '@/lib/logFields'
import { wordsRegExp } from '@/lib/logwatch'
import { labelString } from '@/lib/promql/format'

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
