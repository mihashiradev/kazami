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
