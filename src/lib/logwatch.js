// Words of log rules. Read the same way as in the hub (internal/logwatch/pattern.go):
// case does not matter, * is one character (a digit next to a digit), a standalone * is any word.
const escape = (s) => s.replace(/[\\^$.*+?()[\]{}|/]/g, '\\$&')
const isDigit = (ch) => /^[0-9]$/.test(ch ?? '')
const loose = (f) => /^\*+$/.test(f)

/** A word or phrase → the regular expression text; empty if there is nothing to search for */
export function wordPattern(text) {
  const fields = text.toLowerCase().split(/\s+/).filter(Boolean)
  while (fields.length && loose(fields[0])) fields.shift()
  while (fields.length && loose(fields.at(-1))) fields.pop()
  if (!fields.length) return ''
  const words = fields.map((f) => {
    if (loose(f)) return '\\S+'
    if (/^[1-5]xx$/.test(f)) f = `${f[0]}**`
    return f.replace(/\*+|[^*]+/g, (part, at) => {
      if (part[0] !== '*') return escape(part)
      const near = at ? f[at - 1] : f[at + part.length]
      return (isDigit(near) ? '\\d' : '\\S').repeat(part.length)
    })
  })
  const [first, last] = [fields[0].replace(/^\*+/, ''), fields.at(-1).replace(/\*+$/, '')]
  const head = isDigit(first[0]) ? '(?<![\\p{L}\\p{N}_.,])' : ''
  const tail = isDigit(last.at(-1)) ? '(?![.,]*[\\p{L}\\p{N}_])' : ''
  return head + words.join('\\s+') + tail
}

/** A list of words → an expression that finds any of them; null if there is nothing to search for */
export function wordsRegExp(list) {
  const parts = (list ?? []).map(wordPattern).filter(Boolean)
  return parts.length ? new RegExp(parts.join('|'), 'giu') : null
}
