// Shared by all places that show counts over logs: captions, links and export
import { LEVEL_LABEL, TYPES, nameLabel } from '@/lib/logFields'
import { parseSteps, splitSteps } from '@/lib/logSteps'
import { t, te } from '@/i18n'

/** What else, besides the text, the lines are selected by */
export const LISTS = ['level', 'type', 'project', 'host', 'name']

export const fieldLabel = (f) => (te(`logs.count.usual.${f}`) ? t(`logs.count.usual.${f}`) : f)
export function valueLabel(field, value, projectName) {
  if (field === 'project') return projectName(value)
  if (value === '') return '—'
  if (field === 'level') return LEVEL_LABEL[value] ?? value
  if (field === 'type') return TYPES.find((x) => x.key === value)?.label ?? value
  return field === 'name' ? nameLabel(value) : value
}

/** The address of the logs page with this selection of lines */
export function choiceLink(choice, more = {}) {
  const lists = Object.fromEntries(LISTS.filter((k) => choice[k]?.length).map((k) => [k, choice[k].join(',')]))
  return { path: '/logs', query: { ...lists, ...(choice.query && { q: choice.query }), ...more } }
}

/** What keeps the count from being one number per group, for an alert and a metric; '' means nothing */
export function singleProblem(query) {
  const { steps } = splitSteps(query)
  if (!steps) return t('logs.single.none')
  const q = parseSteps(steps)
  if (!q) return t('logs.count.wrong')
  return q.calls.length > 1 || q.every || q.limit || q.sort || q.asc ? t('logs.single.many') : ''
}

/** Label names for fields, same as in the hub (internal/store/logs/names.go) */
export function labelNames(fields) {
  const out = []
  for (const field of fields) {
    let name = field.replace(/^@/, '').replace(/[^a-zA-Z0-9_]+/g, '_').replace(/^_+|_+$/g, '')
    if (!name || /^\d/.test(name) || field[0] === '@') name = `field_${name}`.replace(/_$/, '')
    let free = name
    for (let n = 2; out.includes(free); n++) free = `${name}_${n}`
    out.push(free)
  }
  return out
}

// ——— Export ———
const UNIT_TEXT = { seconds: 's', bytes: 'bytes', percent: '%' }
/** A row per group, and over time a row per group and step */
export function rowsOf(answer, projectName) {
  const { by, functions, groups, times, stepMs } = answer
  const cells = (g) => Object.fromEntries(by.map((f, i) => [f, f === 'project' ? projectName(g.by[i]) : g.by[i]]))
  const values = (g, k) => Object.fromEntries(functions.map((f, i) => [f.name, g.values[i][k] ?? null]))
  if (!stepMs) return groups.map((g) => ({ ...cells(g), ...values(g, 0) }))
  return groups.flatMap((g) => times.map((ms, k) => ({ time: new Date(ms).toISOString(), ...cells(g), ...values(g, k) })))
}
// Text from the logs must not turn into a formula when the file is opened in a spreadsheet
const safe = (v) => (typeof v === 'string' && /^[=+\-@\t\r]/.test(v) ? `'${v}` : v)
const cell = (v) => {
  const text = String(safe(v) ?? '')
  return /[",\r\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text
}
export function csvOf(answer, projectName) {
  const names = [...(answer.stepMs ? ['time'] : []), ...answer.by, ...answer.functions.map((f) => f.name)]
  const units = Object.fromEntries(answer.functions.map((f) => [f.name, UNIT_TEXT[f.unit]]))
  const rows = rowsOf(answer, projectName).map((r) => names.map((n) => cell(r[n])).join(','))
  // The mark at the start lets spreadsheets recognize UTF-8
  return `\ufeff${[names.map((n) => cell(units[n] ? `${n}, ${units[n]}` : n)).join(','), ...rows].join('\r\n')}\r\n`
}
export const jsonOf = (answer, query, projectName) =>
  `${JSON.stringify({ query, from: answer.from, to: answer.to, stepMs: answer.stepMs, units: Object.fromEntries(answer.functions.map((f) => [f.name, f.unit])), rows: rowsOf(answer, projectName) }, null, 2)}\n`

export function saveFile(name, type, text) {
  const url = URL.createObjectURL(new Blob([text], { type }))
  const a = Object.assign(document.createElement('a'), { href: url, download: name })
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
