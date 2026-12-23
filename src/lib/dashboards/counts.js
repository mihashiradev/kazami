// A widget on a log line count: what to ask and how to turn the answer into series
import { valueLabel } from '@/lib/logCount'
import { joinSteps, parseSteps, quote, splitSteps, stepsText } from '@/lib/logSteps'

export const freshCount = () => ({ query: 'level:error | count by name' })

/** A condition with a dashboard variable: host:$host */
const VARIABLE = /(^|\s)(-?)(@?[\p{L}_][\p{L}\p{N}_.\-/]*:=?)\$([a-zA-Z_]\w*)(?=\s|$)/gu

/** Line selection for the hub: variables substituted, time steps only where they are drawn; null — the text has an error */
export function choiceOf({ type, data }, vars) {
  const { query, ...lists } = data.count
  const { search, steps } = splitSteps(query)
  const count = steps && parseSteps(steps)
  if (!count) return null
  // "All" means no condition
  const text = search.replace(VARIABLE, (all, space, not, field, name) => (!(name in vars) ? all : vars[name] === 'all' || vars[name] == null ? space : `${space}${not}${field}${quote(vars[name])}`))
  const out = { query: joinSteps(text.trim().replace(/\s+/g, ' '), stepsText({ ...count, every: type === 'timeseries' ? count.every || 'auto' : '' })) }
  for (const [k, list] of Object.entries(lists)) {
    const values = (list ?? []).map((v) => (v[0] === '$' && v.slice(1) in vars ? (vars[v.slice(1)] ?? 'all') : v))
    if (values.length && !values.includes('all')) out[k] = values
  }
  return out
}

/** Responses for shapeWidget: one per function. One unit per widget, as for the first function */
export function answersOf(found, projectName) {
  const { by, functions, groups, times } = found
  const unit = functions[0].unit
  const count = (f) => f.fn === 'count' || f.fn === 'uniq'
  return functions.flatMap((f, i) => {
    if (f.unit !== unit) return []
    const whole = groups.every((g) => g.values[i].every((v) => v == null || Number.isInteger(v)))
    return {
      times: times.length ? times : [Date.parse(found.to)],
      unit,
      decimals: count(f) || (unit === 'none' && whole) ? 0 : null,
      names: groups.map((g) => [...g.by.map((v, k) => valueLabel(by[k], v, projectName)), (functions.length > 1 || !by.length) && f.name].filter(Boolean).join(' · ')),
      series: groups.map((g) => ({ labels: { ...Object.fromEntries(by.map((k, n) => [k, g.by[n]])), ...(functions.length > 1 && { __name__: f.name }) }, values: g.values[i] })),
      warnings: found.warnings,
    }
  })
}
