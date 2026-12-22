import { normalize } from './format'

/** Everything that has every query word; title-start matches rank higher */
export function matching(items, query) {
  const q = normalize(query.trim())
  const words = q.split(/\s+/)
  return items
    .map((it) => {
      const title = normalize(it.title)
      const text = normalize(`${it.title} ${it.subtitle ?? ''} ${it.keywords ?? ''}`)
      return words.every((w) => text.includes(w)) ? { it, score: title.startsWith(q) ? 0 : title.includes(q) ? 1 : 2 } : null
    })
    .filter(Boolean)
    .sort((a, b) => a.score - b.score)
    .map((x) => x.it)
}

/** Splits text into parts to highlight a match. */
export function highlight(text, query) {
  const q = normalize(query.trim()).split(/\s+/)[0]
  const at = q ? normalize(text).indexOf(q) : -1
  if (at < 0) return [{ text, hit: false }]
  return [
    { text: text.slice(0, at), hit: false },
    { text: text.slice(at, at + q.length), hit: true },
    { text: text.slice(at + q.length), hit: false },
  ].filter((p) => p.text)
}
