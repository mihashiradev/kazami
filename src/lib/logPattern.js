// Fields from the line text: JSON, key=value pairs and patterns like "<ip> - "<method> <path>" <status>".
// The hub computes by fields (internal/store/logs/fields.go); here is what is visible on screen
// and what the pattern editor needs. The rules are the same as in the hub.
import { USUAL } from './logSteps.js'

const PART = /<(_|[\p{L}_][\p{L}\p{N}_.\-]*)>/gu
export const PART_NAME = /^[\p{L}_][\p{L}\p{N}_.\-]{0,99}$/u
/** Names taken by the regular fields */
export const TAKEN = [...USUAL, 'container', 'service', 'trace_id', 'span_id', '_']

/** Pattern pieces: { before, name } is the text before a part and its name; a tail without a part has name = null */
export function pieces(pattern) {
  const out = []
  let at = 0
  for (const m of pattern.matchAll(PART)) {
    out.push({ before: pattern.slice(at, m.index), name: m[1] })
    at = m.index + m[0].length
  }
  if (at < pattern.length) out.push({ before: pattern.slice(at), name: null })
  return out
}

/** The whole quoted value, if the string starts with one: [value, length] */
function unquote(s) {
  const m = /^"(?:\\.|[^"\\])*"|^`[^`]*`|^'(?:\\.|[^'\\])*'/.exec(s)
  if (!m) return null
  const inside = m[0].slice(1, -1)
  if (m[0][0] === '`') return [inside, m[0].length]
  try {
    return [JSON.parse(`"${m[0][0] === "'" ? inside.replace(/\\'/g, "'").replace(/(?<!\\)"/g, '\\"') : inside}"`), m[0].length]
  } catch {
    return null
  }
}

/** Parts of a line by the pattern: [{ name, value, from, to }] with positions in the line; null: the line does not match */
export function partsOf(pattern, line) {
  const list = pieces(pattern)
  if (!list.length) return null
  const out = []
  let at = line.indexOf(list[0].before)
  if (at < 0) return null
  at += list[0].before.length
  for (let i = 0; i < list.length && list[i].name != null; i++) {
    const next = list[i + 1]?.before ?? ''
    const whole = unquote(line.slice(at))
    const to = whole ? at + whole[1] : next ? line.indexOf(next, at) : line.length
    if (to < 0 || !line.startsWith(next, to)) return null
    if (list[i].name !== '_') out.push({ name: list[i].name, value: whole ? whole[0] : line.slice(at, to), from: at, to })
    at = to + next.length
  }
  return out
}

/** The same in short: { name: value } */
export function matchPattern(pattern, line) {
  const parts = partsOf(pattern, line)
  return parts && Object.fromEntries(parts.map((p) => [p.name, p.value]))
}

const WORD = /[\p{L}\p{N}_.\-/:@%+]*[\p{L}\p{N}][\p{L}\p{N}_.\-/:@%+]*/gu

/**
 * A pattern from the selected parts of a line. marks is [{ from, to, name }] without overlaps.
 * The text between parts differs from line to line, so words in it are replaced with <_>
 * if fewer neighboring lines (others) match with them.
 */
export function patternFrom(line, marks, others = []) {
  const list = [...marks].sort((a, b) => a.from - b.from)
  if (!list.length) return ''
  // Alternation: text that can be generalized, and parts
  const parts = []
  let at = 0
  for (const [k, m] of list.entries()) {
    const text = line.slice(at, m.from)
    let from = 0
    for (const w of text.matchAll(WORD)) {
      parts.push({ text: text.slice(from, w.index) })
      const end = w.index + w[0].length
      const near = (k > 0 && w.index === 0) || end === text.length // right next to a part is its boundary
      const key = /^["']?[=:]/.test(text.slice(end)) || /[=:]$/.test(w[0])
      parts.push({ text: w[0], word: !near && !key, any: !near && !key && !/^[\p{L}]{2,}$/u.test(w[0]) })
      from = end
    }
    parts.push({ text: text.slice(from) }, { text: `<${m.name}>` })
    at = m.to
  }
  // After the last part only its end is needed
  parts.push({ text: /^(?:[^\p{L}\p{N}]+|\p{L}+)/u.exec(line.slice(at))?.[0] ?? '' })
  const build = () => parts.map((p) => (p.any ? '<_>' : p.text)).join('')
  const fits = () => others.filter((l) => matchPattern(build(), l)).length
  let best = fits()
  for (const p of parts) {
    if (!p.word || p.any) continue
    p.any = true
    const n = fits()
    if (n > best) best = n
    else p.any = false
  }
  return build()
}

/** Why the pattern cannot be saved: a text key or '' */
export function patternProblem(pattern) {
  const list = pieces(pattern)
  const names = list.map((p) => p.name).filter((n) => n && n !== '_')
  if (!names.length || names.length > 20) return 'fields'
  if (list.some((p, i) => i > 0 && !p.before)) return 'near'
  if (names.some((n, i) => names.indexOf(n) !== i || TAKEN.includes(n.toLowerCase()))) return 'name'
  return ''
}

const flatten = (value, prefix, out) => {
  for (const [k, v] of Object.entries(value)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object' && !Array.isArray(v)) flatten(v, key, out)
    else if (v != null) out[key] = typeof v === 'string' ? v : JSON.stringify(v)
  }
  return out
}

/** Line fields: { name: { value, from } }. patterns are the pattern texts of its source */
export function lineFields(msg, patterns = []) {
  const out = {}
  const add = (name, value, from) => {
    const key = TAKEN.includes(name.toLowerCase()) ? `@${name}` : name
    if (value !== '' && !out[key]) out[key] = { value, from }
  }
  for (const p of patterns) for (const [name, value] of Object.entries(matchPattern(p, msg) ?? {})) add(name, value, 'pattern')
  if (/^\s*\{/.test(msg)) {
    try {
      for (const [name, value] of Object.entries(flatten(JSON.parse(msg), '', {}))) add(name, value, 'text')
    } catch {
      // this is not JSON
    }
    return out
  }
  let rest = msg
  while (rest) {
    const m = /^([^\s=]*)(=| |$)/.exec(rest)
    if (!m) rest = rest.slice(1)
    else if (m[2] !== '=') rest = rest.slice(m[0].length || 1)
    else {
      rest = rest.slice(m[0].length)
      const whole = unquote(rest)
      const value = whole ? whole[0] : /^\S*/.exec(rest)[0]
      if (PART_NAME.test(m[1])) add(m[1], value, 'text')
      rest = rest.slice((whole ? whole[1] : value.length) + 1)
    }
  }
  return out
}
