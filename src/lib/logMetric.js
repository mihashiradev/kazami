// A metric from logs: what name to suggest for it and how to look at it
import { parseSteps, splitSteps } from '@/lib/logSteps'
import { selector } from '@/lib/promql/format'

const word = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '')
const UNIT = { seconds: '_seconds', bytes: '_bytes', percent: '_percent' }

export const isCounter = (query) => ['count', 'sum'].includes(parseSteps(splitSteps(query).steps ?? '')?.calls[0].fn)

/** A name from the query: the interface tells the unit by its ending, so the name includes it */
export function metricName({ query, level }, unit = 'none') {
  const { search, steps } = splitSteps(query)
  const call = parseSteps(steps ?? '')?.calls[0]
  if (!call) return ''
  const about = level?.length === 1 ? level[0] : (/(?:^|\s)level:=?(\w+)/.exec(search)?.[1] ?? '')
  // For values like "200ms" the hub counts seconds, so the old unit in the name is redundant. Plain numbers stay as they were
  const field = UNIT[unit] ? word(call.field).replace(/_(?:ms|millis|seconds|sec|bytes)$/, '') : word(call.field)
  const parts = [about && `${word(about)}`, field, call.fn === 'count' ? (field ? 'count' : about ? '' : 'matches') : call.fn].filter(Boolean)
  return `log_${parts.join('_')}${UNIT[unit] ?? ''}${call.fn === 'count' || call.fn === 'sum' ? '_total' : ''}`
}

/** A PromQL query that is handy to start with: the increase for a counter, the value itself for the rest */
export const metricExpr = ({ name, type, project }) => {
  const one = selector(name, project ? 'project' : '', project)
  return type === 'counter' ? `increase(${one}[5m])` : one
}
export const metricLink = (m) => ({ path: '/metrics', query: { q: metricExpr(m) } })
