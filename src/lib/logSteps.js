// Count steps after |: "level:error | count by name". The hub runs and validates them
// (internal/store/logs/steps.go), and the builder and the demo need the same parsing here.
// Examples shared by both parsers are in internal/store/logs/testdata/steps.json.

export const FUNCTIONS = ['count', 'uniq', 'sum', 'avg', 'min', 'max', 'p50', 'p90', 'p95', 'p99']
/** Fields that every line has */
export const USUAL = ['level', 'type', 'project', 'host', 'name', 'message']
const MAX_ROWS = 1000
const FUNCTION = /^(?:count|uniq|sum|avg|min|max|p[1-9]\d?)$/i
const FIELD = /^@?[\p{L}_][\p{L}\p{N}_.\-/]*$/u
const STEP = /^\s*(?:count|uniq|sum|avg|min|max|p[1-9]\d?|by|every|top|sort|limit)(?:[^\p{L}\p{N}_]|$)/iu
const SPACE = /\s/

/** Quotes with escaping: [value, where it ended] */
function quoted(s, i) {
  let out = ''
  for (i++; i < s.length; i++) {
    if (s[i] === '\\' && (s[i + 1] === '"' || s[i + 1] === '\\')) out += s[++i]
    else if (s[i] === '"') return [out, i + 1]
    else out += s[i]
  }
  return [out, i]
}

export const quote = (s) => `"${s.replace(/[\\"]/g, '\\$&')}"`

function regexpEnd(s, i) {
  for (let k = i + 1; k < s.length; k++) {
    if (s[k] === '\\') k++
    else if (s[k] === '/') return k > i + 1 && (k + 1 === s.length || SPACE.test(s[k + 1])) ? k : 0
  }
  return 0
}

/** Splits a query into the search and the steps; steps is null if nothing is counted */
export function splitSteps(text) {
  let start = true
  for (let i = 0; i < text.length; ) {
    const ch = text[i]
    const rest = text.slice(i + 1)
    if (SPACE.test(ch)) {
      start = true
      i++
      continue
    }
    if (start && ch === '-' && rest && !SPACE.test(rest[0])) {
      i++
      continue
    }
    if (start && ch === '/' && regexpEnd(text, i)) i = regexpEnd(text, i) + 1
    else if (ch === '"' && (start || ':,='.includes(text[i - 1]))) i = quoted(text, i)[1]
    else if (ch === '|' && rest[0] !== '|' && ((start && /^\s*(?:$|\p{L})/u.test(rest)) || STEP.test(rest))) return { search: text.slice(0, i).trim(), steps: rest.trim() }
    else if (ch === '|') while (text[i] === '|') i++
    else i++
    start = false
  }
  return { search: text.trim(), steps: null }
}

function tokens(s) {
  const out = []
  for (let i = 0; i < s.length; ) {
    if (SPACE.test(s[i])) i++
    else if (s[i] === '"') {
      const [text, end] = quoted(s, i)
      out.push({ text, quoted: true })
      i = end
    } else if ('(),|'.includes(s[i])) out.push({ text: s[i++] })
    else {
      const m = /^[^\s(),|"]+/.exec(s.slice(i))
      out.push({ text: m[0] })
      i += m[0].length
    }
  }
  return out
}

const END = { text: '|' }
class Wrong extends Error {}

export const callText = (c) => (c.field ? `${c.fn}(${fieldText(c.field)})` : c.fn)
export const fieldText = (name) => (FIELD.test(name) && !/^(?:by|every|asc|desc)$/i.test(name) ? name : quote(name))

/**
 * Parsing of the steps: { calls: [{ fn, field }], by, every, sort, asc, limit }; null: the text has an error.
 * every is "5m", "auto" or ''. limit is 0 if not set.
 */
export function parseSteps(text) {
  const list = tokens(text)
  const out = { calls: [], by: [], every: '', sort: '', asc: false, limit: 0 }
  let sorted = false
  const peek = () => list[0] ?? END
  const next = () => list.shift() ?? END
  const is = (tok, ...words) => !tok.quoted && words.includes(tok.text.toLowerCase())
  const isFn = (tok) => !tok.quoted && FUNCTION.test(tok.text)
  const wrong = () => {
    throw new Wrong()
  }
  const name = () => {
    const tok = next()
    // eslint-disable-next-line no-control-regex
    if (!tok.text || tok.text.length > 100 || /[*\\\u0000-\u001f\u007f-\u009f]/.test(tok.text) || (!tok.quoted && (is(tok, 'by', 'every') || !FIELD.test(tok.text)))) wrong()
    return tok.text
  }
  const names = () => {
    for (;;) {
      const one = name()
      if (!out.by.includes(one)) out.by.push(one)
      if (out.by.length > 4) wrong()
      if (!is(peek(), ',')) return
      next()
    }
  }
  const call = () => {
    const c = { fn: next().text.toLowerCase(), field: '' }
    const open = is(peek(), '(')
    if (open) next()
    if (!(c.fn === 'count' && (open ? is(peek(), ')') : true))) c.field = name()
    if (open && !is(next(), ')')) wrong()
    return c
  }
  const groups = () => {
    for (;;) {
      if (is(peek(), 'by')) {
        next()
        if (out.by.length) wrong()
        names()
      } else if (is(peek(), 'every')) {
        next()
        if (out.every) wrong()
        const tok = next()
        const m = /^(\d{1,6})(s|m|h|d)$/i.exec(tok.text)
        if (tok.quoted || (!m && !is(tok, 'auto')) || (m && !Number(m[1]))) wrong()
        out.every = m ? everyText(Number(m[1]) * UNIT[m[2].toLowerCase()]) : 'auto'
      } else return
    }
  }
  const number = (tok) => {
    const n = Number(tok.text)
    return !tok.quoted && /^\d+$/.test(tok.text) && n >= 1 && n <= MAX_ROWS ? n : wrong()
  }
  try {
    if (!list.length) return null
    while (list.length) {
      const tok = peek()
      if (is(tok, '|')) {
        next()
        continue
      }
      if (isFn(tok)) {
        if (out.calls.length) wrong()
        for (;;) {
          if (!isFn(peek())) wrong()
          const c = call()
          if (out.calls.some((x) => callText(x) === callText(c))) wrong()
          out.calls.push(c)
          if (out.calls.length > 5) wrong()
          if (!is(peek(), ',')) break
          next()
        }
        groups()
      } else if (is(tok, 'by', 'every')) groups()
      else if (is(tok, 'top')) {
        next()
        if (out.calls.length || out.by.length || out.limit) wrong()
        out.calls = [{ fn: 'count', field: '' }]
        out.limit = !peek().quoted && /^\d+$/.test(peek().text) ? number(next()) : 10
        if (is(peek(), 'by')) next()
        names()
        groups()
      } else if (is(tok, 'sort')) {
        next()
        if (sorted) wrong()
        sorted = true
        if (is(peek(), 'by')) {
          next()
          if (is(peek(), '|')) wrong()
        }
        if (!is(peek(), '|', 'asc', 'desc')) {
          const called = isFn(peek()) && (is(peek(), 'count') || (list[1] && is(list[1], '(')))
          out.sort = called ? callText(call()) : name()
        }
        if (is(peek(), 'asc', 'desc')) out.asc = is(next(), 'asc')
      } else if (is(tok, 'limit')) {
        next()
        if (out.limit) wrong()
        out.limit = number(next())
      } else wrong()
      if (!is(peek(), '|')) wrong()
    }
    if (!out.calls.length) {
      if (!out.by.length && !out.every) wrong()
      out.calls = [{ fn: 'count', field: '' }]
    }
    if (out.sort && !out.by.includes(out.sort) && !out.calls.some((c) => callText(c) === out.sort)) wrong()
    return out
  } catch (e) {
    if (e instanceof Wrong) return null
    throw e
  }
}

const UNIT = { s: 1, m: 60, h: 3600, d: 86400 }
function everyText(sec) {
  for (const u of ['d', 'h', 'm']) if (sec % UNIT[u] === 0) return `${sec / UNIT[u]}${u}`
  return `${sec}s`
}
/** "5m" → seconds */
export const everySeconds = (text) => Number(text.slice(0, -1)) * UNIT[text.at(-1)]

/** Steps in the normal form, the hub writes them the same way */
export function stepsText({ calls, by, every, sort, asc, limit }) {
  let out = calls.map(callText).join(', ')
  if (by.length) out += ` by ${by.map(fieldText).join(', ')}`
  if (every) out += ` every ${every}`
  if (sort || asc) out += ` | sort${sort ? ` by ${calls.some((c) => callText(c) === sort) ? sort : fieldText(sort)}` : ''}${asc ? ' asc' : ''}`
  if (limit) out += ` | limit ${limit}`
  return out
}

export const joinSteps = (search, steps) => [search, steps && `| ${steps}`].filter(Boolean).join(' ')

/** A "field equals value" condition for search */
export const equals = (field, value) => `${field}:=${/^[\p{L}\p{N}_./:@%+-]+$/u.test(value) ? value : quote(value)}`
