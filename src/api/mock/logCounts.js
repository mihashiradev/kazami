import { computed, shallowRef, watch } from 'vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { projectById } from '@/data/fleetMock'
import { LEVELS } from '@/lib/logFields'
import { lineFields } from '@/lib/logPattern'
import { USUAL, callText, everySeconds, parseSteps, splitSteps, stepsText } from '@/lib/logSteps'
import { LOG_SOURCES, logMatrix, scanLogs, textMatcher } from '@/lib/logStore'
import { normalize } from '@/lib/format'
import { utcOffset } from '@/lib/time'
import { t } from '@/i18n'
import { patterns } from './logPatterns'

// Counting over demo logs. The shape is the same as in hub/logCounts.js, the rules as in the hub (internal/store/logs)
const TIME = { ns: 1e-9, us: 1e-6, µs: 1e-6, ms: 1e-3, s: 1, m: 60, h: 3600 }
const SIZE = { b: 1, kb: 1e3, mb: 1e6, gb: 1e9, kib: 1024, mib: 1024 ** 2, gib: 1024 ** 3 }

/** "12ms" → [0.012, 'seconds']; null means not a number */
function numberOf(text, field = '') {
  const m = /^(-?\d+(?:\.\d+)?)([a-zµ]*)$/i.exec(text ?? '')
  if (!m) return null
  const v = Number(m[1])
  const unit = m[2].toLowerCase()
  if (!unit) return /(^|[_.-])(ms|millis)$/.test(field) ? [v / 1000, 'seconds'] : /(^|[_.-])bytes$/.test(field) ? [v, 'bytes'] : [v, 'none']
  if (TIME[unit]) return [v * TIME[unit], 'seconds']
  return SIZE[unit] ? [v * SIZE[unit], 'bytes'] : null
}

const known = new WeakMap() // the line fields do not change while the patterns are the same
function fieldsOf(line) {
  const hit = known.get(line)
  if (hit?.by === patterns.value) return hit.fields
  const own = patterns.value.filter((p) => p.type === line.src.type && p.name === line.src.name && (p.project ?? '') === (line.src.project?.id ?? ''))
  const fields = { ...lineFields(line.msg, own.map((p) => p.pattern)), ...Object.fromEntries((line.attrs ?? []).map(([k, value]) => [k, { value }])) }
  known.set(line, { by: patterns.value, fields })
  return fields
}

function valueOf(line, field) {
  switch (field) {
    case 'level':
      return line.level
    case 'message':
      return line.msg
    case 'type':
      return line.src.type
    case 'name':
      return line.src.name
    case 'host':
      return line.src.host ?? ''
    case 'project':
      return line.src.project?.id ?? ''
  }
  return fieldsOf(line)[field]?.value
}

const CONDITION = /(^|\s)(-?)(@?[\p{L}_][\p{L}\p{N}_.\-/]*):(>=|<=|>|<|=)?("(?:\\.|[^"\\])*"|[^\s"]+)/gu
const COMPARE = { '>=': (a, b) => a >= b, '<=': (a, b) => a <= b, '>': (a, b) => a > b, '<': (a, b) => a < b }

/** Search condition: { match, tokens }, whether a line matches and what to highlight in it */
export function searchOf(text) {
  const tests = []
  const rest = text.replace(CONDITION, (all, space, not, field, op, raw) => {
    const value = raw.startsWith('"') ? raw.slice(1, -1).replace(/\\(["\\])/g, '$1') : raw
    if (op && op !== '=') {
      const want = numberOf(value, field)
      if (!want) return all
      tests.push((l) => {
        const got = numberOf(valueOf(l, field), field)
        return (!!got && COMPARE[op](got[0], want[0])) === !not
      })
    } else if (op) tests.push((l) => (valueOf(l, field) === value) === !not)
    else tests.push((l) => (normalize(valueOf(l, field) ?? '') === normalize(value) || normalize(l.msg).includes(normalize(`${field}:${value}`))) === !not)
    return space
  })
  const words = textMatcher(rest)
  if (words) tests.push(words)
  return { match: tests.length ? (line) => tests.every((fits) => fits(line)) : null, tokens: normalize(rest.trim()).split(/\s+/).filter(Boolean) }
}

function stepOf(every, from, to) {
  if (!every) return 0
  if (every !== 'auto') return everySeconds(every) * 1000
  return [10, 30, 60, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400].map((s) => s * 1000).find((s) => (to - from) / s <= 120) ?? 86_400_000
}

function result(fn, list) {
  if (fn === 'count') return list.length
  if (fn === 'uniq') return new Set(list).size
  if (!list.length) return null
  if (fn === 'sum' || fn === 'avg') return list.reduce((n, v) => n + v, 0) / (fn === 'avg' ? list.length : 1)
  const sorted = [...list].sort((a, b) => a - b)
  if (fn === 'min') return sorted[0]
  if (fn === 'max') return sorted.at(-1)
  return sorted[Math.min(sorted.length - 1, Math.floor((Number(fn.slice(1)) / 100) * sorted.length))]
}

const wrong = (text) => Object.assign(new Error(text), { text })

/** Counting over lines: the reply has the same form as the hub's */
export function countLines(lines, stepsSource, from, to) {
  const q = parseSteps(stepsSource)
  if (!q) throw wrong(t('logs.count.wrong'))
  const { calls, by } = q
  for (const c of calls) if (c.field && USUAL.includes(c.field) && c.fn !== 'count' && c.fn !== 'uniq') throw wrong(t('logs.count.notNumber', { field: c.field }))
  const stepMs = stepOf(q.every, from, to)
  const shift = utcOffset(from) * 60_000
  const start = stepMs ? Math.floor((from + shift) / stepMs) * stepMs - shift : from
  const points = stepMs ? Math.floor((to - 1 - start) / stepMs) + 1 : 1
  if (points > 1000) throw wrong(t('logs.count.tooShort', { every: q.every }))
  const units = calls.map(() => 'none')
  const any = calls.some((c) => c.fn === 'count' && !c.field)
  const groups = new Map()
  for (const line of lines) {
    const values = by.map((f) => valueOf(line, f))
    if (values.some((v, i) => v == null && !USUAL.includes(by[i]))) continue
    const counted = calls.map((c, i) => {
      if (!c.field) return true
      const text = valueOf(line, c.field)
      if (text == null || text === '' || c.fn === 'count' || c.fn === 'uniq') return text || null
      const got = numberOf(text, c.field)
      if (got && got[1] !== 'none') units[i] = got[1]
      return got ? got[0] : null
    })
    if (!any && counted.every((v) => v == null)) continue
    const key = JSON.stringify(values)
    if (!groups.has(key)) groups.set(key, { by: values, lists: calls.map(() => Array.from({ length: points }, () => [])) })
    const at = stepMs ? Math.floor((line.ts - start) / stepMs) : 0
    counted.forEach((v, i) => v != null && groups.get(key).lists[i][at]?.push(v))
  }
  const names = calls.map(callText)
  const list = [...groups.values()].map((g) => ({
    by: g.by,
    values: g.lists.map((one, i) => one.map((v) => result(calls[i].fn, v))),
    whole: g.lists.map((one, i) => result(calls[i].fn, one.flat())),
  }))
  const key = q.sort ? names.indexOf(q.sort) : 0
  const column = q.sort ? by.indexOf(q.sort) : -1
  const order = q.asc ? 1 : -1
  list.sort((a, b) =>
    (column >= 0 ? order * a.by[column].localeCompare(b.by[column], 'en', { numeric: true }) : order * ((a.whole[key] ?? -Infinity) - (b.whole[key] ?? -Infinity))) || String(a.by).localeCompare(String(b.by)))
  const limit = Math.min(q.limit || (stepMs ? 10 : 100), stepMs ? 50 : 1000)
  return {
    steps: stepsText(q), stepMs, by, times: stepMs ? Array.from({ length: points }, (_, i) => start + i * stepMs) : [],
    functions: calls.map((c, i) => ({ name: names[i], fn: c.fn, field: c.field, unit: units[i] })),
    groups: list.slice(0, limit).map(({ by: values, values: v }) => ({ by: values, values: v })),
    more: list.length > limit, warnings: [],
  }
}

/** lines: the lines that match the search (called only if there is something to count) */
export function useCounts({ lines, steps, from, to }) {
  const state = shallowRef({ answer: null, failed: '' })
  watch(
    () => steps() && [steps(), lines(), from.value, to.value, patterns.value],
    (now) => {
      if (!now) return void (state.value = { answer: null, failed: '' })
      try {
        const range = { from: new Date(from.value).toISOString(), to: new Date(to.value).toISOString() }
        state.value = { answer: { ...range, ...countLines(now[1], steps(), from.value, to.value) }, failed: '' }
      } catch (e) {
        if (!e.text) throw e
        state.value = { answer: null, failed: e.text }
      }
    },
    { immediate: true },
  )
  const fields = computed(() => (steps() ? fieldList(lines()) : []))
  return {
    answer: computed(() => state.value.answer),
    failed: computed(() => state.value.failed),
    busy: shallowRef(false),
    fields,
    projectName: countedProject,
    reload: () => {},
  }
}

// ——— Counting outside the logs page: widgets, alerts, metrics ———
const LINES = 100_000 // the browser scans this many lines at a time
/** Lines that match the selection: { query, level, type, project, host, name } */
export function linesFor(M, choice, from, to) {
  const fits = (list, v) => !list?.length || list.includes(v)
  const sources = LOG_SOURCES.filter((s) => fits(choice.type, s.type) && fits(choice.project, s.project?.id ?? '-') && fits(choice.host, s.host) && fits(choice.name, s.name))
  const { match } = searchOf(splitSteps(choice.query ?? '').search)
  return scanLogs(M, { sources, levelMask: LEVELS.map((l) => fits(choice.level, l)), match, hist: false, from, to, limit: Infinity, budget: LINES }).lines
}
export function countChoice(M, choice, from, to) {
  return { ...countLines(linesFor(M, choice, from, to), splitSteps(choice.query).steps ?? '', from, to), from: new Date(from).toISOString(), to: new Date(to).toISOString() }
}
export const countedProject = (id) => projectById(id)?.name ?? t('sources.tokens.noProject')

function fieldList(lines) {
  const all = new Map()
  for (const line of lines.slice(0, 500)) {
    for (const [name, { value, from: place }] of Object.entries(fieldsOf(line))) {
      const was = all.get(name) ?? { name, from: place, number: true, example: value, lines: 0 }
      all.set(name, { ...was, number: was.number && !!numberOf(value), lines: was.lines + 1 })
    }
  }
  return [...all.values()].sort((a, b) => b.lines - a.lines || a.name.localeCompare(b.name))
}
/** Fields for the builder; choice is a function, null while they are not needed */
export function useLogFields(choice) {
  const tel = useTelemetry()
  const asked = computed(() => JSON.stringify(choice()))
  return computed(() => {
    const c = JSON.parse(asked.value)
    if (!c) return []
    const M = logMatrix(tel)
    return fieldList(linesFor(M, c, M.start, M.end))
  })
}
