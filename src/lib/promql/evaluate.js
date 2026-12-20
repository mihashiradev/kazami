// Evaluating PromQL as a range query: the expression is computed at all
// points of the period at once. A value is a scalar (a number per point), a vector (series
// with labels) or a "matrix" (series with a [5m] window, only as a function argument).
// An empty point (null) means no data: the host was silent or a filter dropped it.
import { t } from '@/i18n'
import { PromqlError, RANGE_FUNCTIONS } from './parse'

const sigOf = (labels, keep = null, drop = null) =>
  Object.keys(labels)
    .filter((k) => k !== '__name__' && (!keep || keep.includes(k)) && (!drop || !drop.includes(k)))
    .sort()
    .map((k) => `${k}=${labels[k]}`)
    .join(',')

const dropName = (labels) => {
  const { __name__, ...rest } = labels
  return rest
}

function matchOne(m, v) {
  const value = v ?? ''
  if (m.op === '=') return value === m.value
  if (m.op === '!=') return value !== m.value
  if (m.op === '=~') return m.re.test(value)
  return !m.re.test(value)
}

/**
 * Evaluates the AST against store ({ times, stepMs, series(name), has(name) }).
 * Returns { kind: 'vector' | 'scalar', series | values, warnings }.
 */
export function evaluate(ast, store) {
  const N = store.times.length
  const warnings = new Set()

  const scalar = (values) => ({ kind: 'scalar', values })
  const vector = (series) => ({ kind: 'vector', series })

  function select(node) {
    const nameM = node.matchers.find((m) => m.label === '__name__')
    const names = node.name ? [node.name] : []
    if (!node.name && nameM) {
      // {__name__=~"host_.*"}: try all known metrics
      for (const n of store.names()) if (matchOne(nameM, n)) names.push(n)
    }
    const out = []
    for (const name of names) {
      if (!store.has(name)) throw new PromqlError(t('promql.err.noMetric', { name }), node.pos)
      for (const s of store.series(name)) {
        const labels = { __name__: name, ...s.labels }
        if (node.matchers.every((m) => m.label === '__name__' || matchOne(m, labels[m.label]))) {
          out.push({ labels, values: s.values })
        }
      }
    }
    return out
  }

  // Indexes of the points that fall into the window [t - range, t]
  function windowStart(i, range) {
    const span = Math.floor(range / store.stepMs)
    if (span < 1) warnings.add(t('promql.warn.windowSmall', { min: Math.round(store.stepMs / 60000) }))
    return Math.max(0, i - Math.max(1, span))
  }

  function rangeFn(fn, matrix, range) {
    return matrix.map((s) => {
      const v = s.values
      const values = new Array(N).fill(null)
      for (let i = 0; i < N; i++) {
        const a = windowStart(i, range)
        const pts = []
        for (let k = a; k <= i; k++) if (v[k] != null) pts.push(k)
        if (!pts.length) continue
        const first = pts[0]
        const last = pts.at(-1)
        const seconds = ((last - first) * store.stepMs) / 1000
        if (['rate', 'irate', 'increase', 'delta'].includes(fn)) {
          if (pts.length < 2) continue
          if (fn === 'irate') {
            const p = pts.at(-2)
            const d = v[last] >= v[p] ? v[last] - v[p] : v[last]
            values[i] = d / (((last - p) * store.stepMs) / 1000)
            continue
          }
          if (fn === 'delta') {
            values[i] = v[last] - v[first]
            continue
          }
          // The counter may have reset (a process restart), then we count from zero
          let inc = 0
          for (let k = 1; k < pts.length; k++) {
            const d = v[pts[k]] - v[pts[k - 1]]
            inc += d >= 0 ? d : v[pts[k]]
          }
          values[i] = fn === 'increase' ? inc : inc / seconds
          continue
        }
        const vals = pts.map((k) => v[k])
        values[i] =
          fn === 'avg_over_time' ? vals.reduce((x, y) => x + y, 0) / vals.length
          : fn === 'min_over_time' ? Math.min(...vals)
          : fn === 'max_over_time' ? Math.max(...vals)
          : fn === 'sum_over_time' ? vals.reduce((x, y) => x + y, 0)
          : fn === 'count_over_time' ? vals.length
          : vals.at(-1)
      }
      return { labels: dropName(s.labels), values }
    })
  }

  const mapValues = (val, f) =>
    val.kind === 'scalar'
      ? scalar(val.values.map((x) => (x == null ? null : f(x))))
      : vector(val.series.map((s) => ({ labels: dropName(s.labels), values: s.values.map((x) => (x == null ? null : f(x))) })))

  const scalarArg = (node, fn) => {
    const v = ev(node)
    if (v.kind !== 'scalar') throw new PromqlError(t('promql.err.needNumber', { fn }), node.pos)
    return v.values
  }

  function call(node) {
    const { fn, args } = node
    if (RANGE_FUNCTIONS.includes(fn)) {
      const arg = args[0]
      if (args.length !== 1 || arg.type !== 'sel' || !arg.range) {
        throw new PromqlError(t('promql.err.needRange', { fn }), node.pos)
      }
      return vector(rangeFn(fn, select(arg), arg.range))
    }
    if (fn === 'vector') return vector([{ labels: {}, values: scalarArg(args[0], fn) }])
    const v = ev(args[0] ?? { type: 'num', value: NaN, pos: node.pos })
    if (v.kind !== 'vector' && !['abs', 'ceil', 'floor', 'round', 'sqrt'].includes(fn)) {
      throw new PromqlError(t('promql.err.needSeries', { fn }), node.pos)
    }
    if (fn === 'abs') return mapValues(v, Math.abs)
    if (fn === 'ceil') return mapValues(v, Math.ceil)
    if (fn === 'floor') return mapValues(v, Math.floor)
    if (fn === 'sqrt') return mapValues(v, Math.sqrt)
    if (fn === 'round') {
      const to = args[1] ? scalarArg(args[1], fn)[0] : 1
      return mapValues(v, (x) => Math.round(x / to) * to)
    }
    if (fn === 'clamp_min') {
      const lo = scalarArg(args[1], fn)[0]
      return mapValues(v, (x) => Math.max(lo, x))
    }
    if (fn === 'clamp_max') {
      const hi = scalarArg(args[1], fn)[0]
      return mapValues(v, (x) => Math.min(hi, x))
    }
    if (fn === 'clamp') {
      const lo = scalarArg(args[1], fn)[0]
      const hi = scalarArg(args[2], fn)[0]
      return mapValues(v, (x) => Math.min(hi, Math.max(lo, x)))
    }
    if (fn === 'sort' || fn === 'sort_desc') {
      const last = (s) => s.values.findLast((x) => x != null) ?? -Infinity
      const dir = fn === 'sort' ? 1 : -1
      return vector([...v.series].sort((a, b) => dir * (last(a) - last(b))))
    }
    throw new PromqlError(t('promql.err.fnUnsupported', { fn }), node.pos)
  }

  function aggregate(node) {
    const v = ev(node.expr)
    if (v.kind !== 'vector') throw new PromqlError(t('promql.err.needSeries', { fn: node.op }), node.pos)
    const g = node.grouping
    const keyLabels = (labels) => {
      const l = dropName(labels)
      if (!g) return {}
      if (g.kind === 'by') return Object.fromEntries(g.labels.filter((k) => k in l).map((k) => [k, l[k]]))
      return Object.fromEntries(Object.entries(l).filter(([k]) => !g.labels.includes(k)))
    }
    const groups = new Map()
    for (const s of v.series) {
      const kl = keyLabels(s.labels)
      const key = sigOf(kl)
      if (!groups.has(key)) groups.set(key, { labels: kl, members: [] })
      groups.get(key).members.push(s)
    }

    if (node.op === 'topk' || node.op === 'bottomk') {
      const k = Math.max(0, Math.floor(scalarArg(node.param, node.op)[0]))
      const out = []
      for (const { members } of groups.values()) {
        const kept = members.map((s) => ({ labels: s.labels, values: new Array(N).fill(null) }))
        for (let i = 0; i < N; i++) {
          const ranked = members
            .map((s, idx) => ({ idx, x: s.values[i] }))
            .filter((r) => r.x != null)
            .sort((a, b) => (node.op === 'topk' ? b.x - a.x : a.x - b.x))
            .slice(0, k)
          for (const r of ranked) kept[r.idx].values[i] = r.x
        }
        out.push(...kept.filter((s) => s.values.some((x) => x != null)))
      }
      return vector(out)
    }

    const out = []
    for (const { labels, members } of groups.values()) {
      const values = new Array(N).fill(null)
      for (let i = 0; i < N; i++) {
        const xs = members.map((s) => s.values[i]).filter((x) => x != null)
        if (!xs.length) continue
        values[i] =
          node.op === 'sum' ? xs.reduce((a, b) => a + b, 0)
          : node.op === 'avg' ? xs.reduce((a, b) => a + b, 0) / xs.length
          : node.op === 'min' ? Math.min(...xs)
          : node.op === 'max' ? Math.max(...xs)
          : xs.length
      }
      out.push({ labels, values })
    }
    return vector(out)
  }

  const ARITH = {
    '+': (a, b) => a + b,
    '-': (a, b) => a - b,
    '*': (a, b) => a * b,
    '/': (a, b) => (b === 0 ? null : a / b),
    '%': (a, b) => (b === 0 ? null : a % b),
    '^': (a, b) => a ** b,
  }
  const CMP = {
    '==': (a, b) => a === b,
    '!=': (a, b) => a !== b,
    '>': (a, b) => a > b,
    '<': (a, b) => a < b,
    '>=': (a, b) => a >= b,
    '<=': (a, b) => a <= b,
  }

  function binary(node) {
    const l = ev(node.lhs)
    const r = ev(node.rhs)
    const isCmp = node.op in CMP
    const apply = (a, b) => {
      if (a == null || b == null) return null
      if (isCmp) return CMP[node.op](a, b) ? a : null
      return ARITH[node.op](a, b)
    }

    if (l.kind === 'scalar' && r.kind === 'scalar') {
      if (isCmp) throw new PromqlError(t('promql.err.cmpScalars'), node.pos)
      return scalar(l.values.map((a, i) => apply(a, r.values[i])))
    }
    // Vector and number: the number applies to each series; on comparison the series is filtered
    if (l.kind === 'vector' && r.kind === 'scalar') {
      return vector(
        l.series.map((s) => ({ labels: isCmp ? s.labels : dropName(s.labels), values: s.values.map((a, i) => apply(a, r.values[i])) })),
      )
    }
    if (l.kind === 'scalar' && r.kind === 'vector') {
      return vector(
        r.series.map((s) => ({
          labels: isCmp ? s.labels : dropName(s.labels),
          // for comparison we keep the series value, as in Prometheus
          values: s.values.map((b, i) => (isCmp ? (b != null && CMP[node.op](l.values[i], b) ? b : null) : apply(l.values[i], b))),
        })),
      )
    }
    // Vector and vector: pairs of series with the same labels (or by on/ignoring)
    const m = node.matching
    const sig = (labels) => (m?.kind === 'on' ? sigOf(labels, m.labels) : sigOf(labels, null, m?.kind === 'ignoring' ? m.labels : null))
    const right = new Map()
    for (const s of r.series) {
      const k = sig(s.labels)
      if (right.has(k)) throw new PromqlError(t('promql.err.dupRight'), node.pos)
      right.set(k, s)
    }
    const out = []
    for (const s of l.series) {
      const other = right.get(sig(s.labels))
      if (!other) continue
      const labels = isCmp ? s.labels : m?.kind === 'on' ? Object.fromEntries(m.labels.filter((k) => k in s.labels).map((k) => [k, s.labels[k]])) : dropName(s.labels)
      out.push({ labels, values: s.values.map((a, i) => apply(a, other.values[i])) })
    }
    if (!out.length && l.series.length && r.series.length) {
      warnings.add(t('promql.warn.noMatch'))
    }
    return vector(out)
  }

  function ev(node) {
    switch (node.type) {
      case 'num':
        return scalar(new Array(N).fill(node.value))
      case 'paren':
        return ev(node.expr)
      case 'neg':
        return mapValues(ev(node.expr), (x) => -x)
      case 'sel':
        if (node.range) throw new PromqlError(t('promql.err.rangeToFn', { range: node.rangeText }), node.pos)
        return vector(select(node))
      case 'call':
        return call(node)
      case 'agg':
        return aggregate(node)
      case 'bin':
        return binary(node)
      default:
        throw new PromqlError(t('promql.err.badExpr'), node.pos ?? 0)
    }
  }

  const result = ev(ast)
  // Series without a single point are not shown (like an empty Prometheus result)
  if (result.kind === 'vector') result.series = result.series.filter((s) => s.values.some((x) => x != null))
  return { ...result, warnings: [...warnings] }
}
