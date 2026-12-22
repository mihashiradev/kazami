import { normalize } from '@/lib/format'

/**
 * Splits text into parts to highlight matches (without v-html).
 * tokens are the already normalized query words.
 */
export function highlightParts(text, tokens) {
  if (!tokens?.length) return [{ text }]
  const low = normalize(text)
  const marks = new Array(text.length).fill(false)
  for (const tok of tokens) {
    let i = low.indexOf(tok)
    while (i >= 0) {
      marks.fill(true, i, i + tok.length)
      i = low.indexOf(tok, i + tok.length)
    }
  }
  return split(text, marks)
}

function split(text, marks) {
  const out = []
  let i = 0
  while (i < text.length) {
    let j = i
    while (j < text.length && marks[j] === marks[i]) j++
    out.push({ text: text.slice(i, j), hit: marks[i] })
    i = j
  }
  return out
}

const LETTER = '[\\p{L}\\p{N}_]'
const isLetter = (ch) => new RegExp(LETTER, 'u').test(ch ?? '')
const escape = (s) => s.replace(/[\\^$.*+?()[\]{}|/]/g, '\\$&')

/** A search condition → a regular expression for highlighting; null if the browser does not understand it */
function termPattern({ kind, any }) {
  try {
    if (kind === 'part') return new RegExp(escape(any[0]).replace(/[её]/gi, '[её]'), 'giu')
    if (kind === 'regexp') {
      const quiet = any[0].startsWith('(?i)')
      const source = any[0].replace(/^\(\?i\)/, '').replace(/\\p([LN])/g, '\\p{$1}') // \pL in Go is \p{L} here
      return new RegExp(source, quiet ? 'giu' : 'gu')
    }
    const one = (s) => (isLetter(s[0]) ? `(?<!${LETTER})` : '') + escape(s) + (kind === 'word' && isLetter(s.at(-1)) ? `(?!${LETTER})` : '')
    return new RegExp(any.map(one).join('|'), 'gu')
  } catch {
    return null
  }
}

/** Highlighting by the conditions the hub parsed: (text) => [{ text, hit }] */
export function termMarker(terms) {
  const patterns = terms.map(termPattern).filter(Boolean)
  return (text) => {
    if (!patterns.length) return [{ text }]
    const marks = new Array(text.length).fill(false)
    for (const re of patterns) for (const m of text.matchAll(re)) marks.fill(true, m.index, m.index + m[0].length)
    return split(text, marks)
  }
}
