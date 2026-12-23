// Query builder: simple "function of a metric with conditions, grouped by labels" queries
// are converted to fields and back. Anything more complex stays as text.
import { RANGE_FUNCTIONS, parse } from './parse'

export const GROUPINGS = ['sum', 'avg', 'min', 'max', 'count', 'topk', 'bottomk']
export { RANGE_FUNCTIONS }
export const WINDOWS = ['1m', '5m', '15m', '30m', '1h', '6h', '1d']
const NAME = /^[a-zA-Z_:][\w:]*$/

export const emptyShape = (metric = '') => ({ metric, filters: [], fn: '', window: '5m', agg: '', top: 5, by: [] })

/** Fields → query text */
export function shapeText({ metric, filters, fn, window, agg, top, by }) {
  const inside = filters.filter((f) => f.label).map((f) => `${f.label}${f.op}${JSON.stringify(f.value)}`)
  let out = metric + (inside.length ? `{${inside.join(', ')}}` : '')
  if (fn) out = `${fn}(${out}[${window}])`
  if (!agg) return out
  if (agg.endsWith('k')) return `${agg}(${top}, ${out})`
  return `${agg}${by.length ? ` by (${by.join(', ')}) ` : ''}(${out})`
}

/** Text → fields; null: the query is too complex for the builder */
export function shapeOf(text) {
  if (!text.trim()) return emptyShape()
  let node
  try {
    node = parse(text)
  } catch {
    return null
  }
  const out = emptyShape()
  if (node.type === 'agg') {
    const ranked = node.op.endsWith('k')
    if (ranked ? node.grouping || node.param?.type !== 'num' : node.grouping && node.grouping.kind !== 'by') return null
    out.agg = node.op
    if (ranked) out.top = node.param.value
    out.by = node.grouping?.labels ?? []
    node = node.expr
  }
  if (node.type === 'call') {
    if (!RANGE_FUNCTIONS.includes(node.fn) || node.args.length !== 1 || !node.args[0].range) return null
    out.fn = node.fn
    node = node.args[0]
    out.window = node.rangeText
  } else if (node.range) return null
  if (node.type !== 'sel' || !node.name || !NAME.test(node.name)) return null
  out.metric = node.name
  out.filters = node.matchers.map(({ label, op, value }) => ({ label, op, value }))
  return /#/.test(text) ? null : out // the comment would be lost
}

/** The function a metric is usually viewed with: a counter through rate() */
export const usualFn = (type) => (type === 'counter' ? 'rate' : '')
