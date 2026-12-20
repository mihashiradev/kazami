// Parsing a subset of PromQL that is enough for the metrics explorer:
//   selectors:    metric{label="v", label!="v", label=~"re", label!~"re"} and [5m]
//   functions:    rate, irate, increase, delta, *_over_time, abs, round, clamp…
//   aggregations: sum/avg/min/max/count (by|without), topk/bottomk
//   operators:    + - * / % ^, comparisons == != > < >= <= (as a filter), on/ignoring
// A parse error is a PromqlError with a position, to show it right under the query.
import { t as tr } from '@/i18n'

export class PromqlError extends Error {
  constructor(message, pos) {
    super(message)
    this.pos = pos
  }
}

export const AGGREGATIONS = ['sum', 'avg', 'min', 'max', 'count', 'topk', 'bottomk']
export const RANGE_FUNCTIONS = [
  'rate',
  'irate',
  'increase',
  'delta',
  'avg_over_time',
  'min_over_time',
  'max_over_time',
  'sum_over_time',
  'count_over_time',
  'last_over_time',
]
export const FUNCTIONS = ['abs', 'ceil', 'floor', 'round', 'sqrt', 'clamp', 'clamp_min', 'clamp_max', 'sort', 'sort_desc', 'vector']

const DURATION = { ms: 1, s: 1000, m: 60000, h: 3600000, d: 86400000, w: 604800000 }

/** "1h30m" → milliseconds */
export function parseDuration(text) {
  const re = /(\d+)(ms|s|m|h|d|w)/gy
  let ms = 0
  let m
  let end = 0
  while ((m = re.exec(text))) {
    ms += Number(m[1]) * DURATION[m[2]]
    end = re.lastIndex
  }
  return end === text.length && ms > 0 ? ms : null
}

// ——— Lexer ———

const OPERATORS = ['==', '!=', '>=', '<=', '=~', '!~', '+', '-', '*', '/', '%', '^', '>', '<', '=', '(', ')', '{', '}', '[', ']', ',']

export function tokenize(src) {
  const out = []
  let i = 0
  while (i < src.length) {
    const ch = src[i]
    if (/\s/.test(ch)) {
      i++
      continue
    }
    if (ch === '#') {
      while (i < src.length && src[i] !== '\n') i++
      continue
    }
    if (/[0-9]/.test(ch) || (ch === '.' && /[0-9]/.test(src[i + 1] ?? ''))) {
      const m = /^((?:\d+(?:ms|s|m|h|d|w))+)(?![a-z0-9])|^\d*\.?\d+(?:e[+-]?\d+)?/i.exec(src.slice(i))
      out.push({ type: m[1] ? 'duration' : 'number', text: m[0], pos: i })
      i += m[0].length
      continue
    }
    if (/[a-zA-Z_:]/.test(ch)) {
      const m = /^[a-zA-Z_:][a-zA-Z0-9_:]*/.exec(src.slice(i))
      out.push({ type: 'ident', text: m[0], pos: i })
      i += m[0].length
      continue
    }
    if (ch === '"' || ch === "'" || ch === '`') {
      let j = i + 1
      let value = ''
      while (j < src.length && src[j] !== ch) {
        if (src[j] === '\\' && ch !== '`') {
          value += src[j + 1] ?? ''
          j += 2
        } else value += src[j++]
      }
      if (j >= src.length) throw new PromqlError(tr('promql.err.unclosedString'), i)
      out.push({ type: 'string', text: src.slice(i, j + 1), value, pos: i })
      i = j + 1
      continue
    }
    const op = OPERATORS.find((o) => src.startsWith(o, i))
    if (!op) throw new PromqlError(tr('promql.err.badChar', { ch }), i)
    out.push({ type: 'op', text: op, pos: i })
    i += op.length
  }
  out.push({ type: 'eof', text: '', pos: src.length })
  return out
}

// ——— Parser (recursive descent by precedence) ———

const PRECEDENCE = [['==', '!=', '>', '<', '>=', '<='], ['+', '-'], ['*', '/', '%']]

export function parse(src) {
  if (!src.trim()) throw new PromqlError(tr('promql.err.empty'), 0)
  const toks = tokenize(src)
  let p = 0
  const peek = () => toks[p]
  const next = () => toks[p++]
  const isOp = (text) => peek().type === 'op' && peek().text === text
  const isWord = (text) => peek().type === 'ident' && peek().text === text
  function expect(text) {
    const t = next()
    if (t.text !== text) {
      throw new PromqlError(t.type === 'eof' ? tr('promql.err.cutExpected', { text }) : tr('promql.err.expectedGot', { text, got: t.text }), t.pos)
    }
    return t
  }

  function labelList() {
    expect('(')
    const labels = []
    while (!isOp(')')) {
      const t = next()
      if (t.type !== 'ident') throw new PromqlError(tr('promql.err.labelName'), t.pos)
      labels.push(t.text)
      if (!isOp(')')) expect(',')
    }
    expect(')')
    return labels
  }

  function binary(level) {
    if (level === PRECEDENCE.length) return power()
    let lhs = binary(level + 1)
    while (peek().type === 'op' && PRECEDENCE[level].includes(peek().text)) {
      const opTok = next()
      let matching = null
      if (isWord('bool')) throw new PromqlError(tr('promql.err.boolUnsupported'), peek().pos)
      if (isWord('on') || isWord('ignoring')) {
        const kind = next().text
        matching = { kind, labels: labelList() }
      }
      const rhs = binary(level + 1)
      lhs = { type: 'bin', op: opTok.text, lhs, rhs, matching, pos: opTok.pos }
    }
    return lhs
  }

  function power() {
    const base = unary()
    if (isOp('^')) {
      const t = next()
      return { type: 'bin', op: '^', lhs: base, rhs: power(), matching: null, pos: t.pos }
    }
    return base
  }

  function unary() {
    if (isOp('-') || isOp('+')) {
      const t = next()
      const expr = unary()
      return t.text === '-' ? { type: 'neg', expr, pos: t.pos } : expr
    }
    return postfix(primary())
  }

  // [5m] after a selector is a selection over a window
  function postfix(node) {
    if (!isOp('[')) return node
    const t = next()
    if (node.type !== 'sel') throw new PromqlError(tr('promql.err.rangeAfterName'), t.pos)
    const d = next()
    const ms = d.type === 'duration' || d.type === 'number' ? parseDuration(d.text) : null
    if (!ms) throw new PromqlError(tr('promql.err.durationExpected'), d.pos)
    expect(']')
    if (isWord('offset')) throw new PromqlError(tr('promql.err.offsetUnsupported'), peek().pos)
    return { ...node, range: ms, rangeText: d.text }
  }

  function primary() {
    const t = peek()
    if (t.type === 'number') {
      next()
      return { type: 'num', value: Number(t.text), pos: t.pos }
    }
    if (t.type === 'op' && t.text === '(') {
      next()
      const e = binary(0)
      if (peek().type === 'eof') throw new PromqlError(tr('promql.err.noClosingParen'), peek().pos)
      expect(')')
      return { type: 'paren', expr: e, pos: t.pos }
    }
    if (t.type === 'op' && t.text === '{') return selector(null, t.pos)
    if (t.type !== 'ident') {
      throw new PromqlError(t.type === 'eof' ? tr('promql.err.cut') : tr('promql.err.unexpected', { text: t.text }), t.pos)
    }

    next()
    const name = t.text
    if (AGGREGATIONS.includes(name) && (isOp('(') || isWord('by') || isWord('without'))) return aggregation(name, t.pos)
    if (isOp('(')) return call(name, t.pos)
    return selector(name, t.pos)
  }

  function aggregation(op, pos) {
    let grouping = null
    const readGrouping = () => {
      if (isWord('by') || isWord('without')) {
        const kind = next().text
        grouping = { kind, labels: labelList() }
      }
    }
    readGrouping()
    expect('(')
    let param = null
    if (op === 'topk' || op === 'bottomk') {
      param = binary(0)
      expect(',')
    }
    const expr = binary(0)
    if (peek().type === 'eof') throw new PromqlError(tr('promql.err.noClosingParen'), peek().pos)
    expect(')')
    if (!grouping) readGrouping()
    return { type: 'agg', op, grouping, param, expr, pos }
  }

  function call(fn, pos) {
    if (!RANGE_FUNCTIONS.includes(fn) && !FUNCTIONS.includes(fn)) {
      throw new PromqlError(tr('promql.err.unknownFn', { fn }), pos)
    }
    expect('(')
    const args = []
    while (!isOp(')')) {
      args.push(binary(0))
      if (peek().type === 'eof') throw new PromqlError(tr('promql.err.noClosingParen'), peek().pos)
      if (!isOp(')')) expect(',')
    }
    expect(')')
    return { type: 'call', fn, args, pos }
  }

  function selector(name, pos) {
    const matchers = []
    if (isOp('{')) {
      next()
      while (!isOp('}')) {
        const l = next()
        if (l.type !== 'ident') throw new PromqlError(tr('promql.err.labelName'), l.pos)
        const op = next()
        if (!['=', '!=', '=~', '!~'].includes(op.text)) throw new PromqlError(tr('promql.err.matcherOp'), op.pos)
        const v = next()
        if (v.type !== 'string') throw new PromqlError(tr('promql.err.labelQuoted'), v.pos)
        let re = null
        if (op.text.includes('~')) {
          try {
            re = new RegExp(`^(?:${v.value})$`)
          } catch {
            throw new PromqlError(tr('promql.err.badRegex'), v.pos)
          }
        }
        matchers.push({ label: l.text, op: op.text, value: v.value, re })
        if (!isOp('}')) expect(',')
      }
      expect('}')
    }
    if (!name && !matchers.some((m) => m.label === '__name__')) {
      throw new PromqlError(tr('promql.err.needName'), pos)
    }
    return { type: 'sel', name, matchers, range: null, pos }
  }

  const ast = binary(0)
  if (peek().type !== 'eof') throw new PromqlError(tr('promql.err.trailing', { text: peek().text }), peek().pos)
  return ast
}
