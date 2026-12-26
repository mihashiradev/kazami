import { LEVELS } from '@/lib/logFields'

/** Numbers, addresses and time differ in similar lines: lines are grouped by the rest */
const shape = (msg) => msg.replace(/\b[0-9a-f]{6,}\b/gi, '#').replace(/\d+([.,]\d+)*/g, '#')

/**
 * Similar lines together: errors first, then by the number of repeats.
 * @param {{ level: string, msg: string, ts: number }[]} lines newest first
 */
export function foldLines(lines, limit = 6) {
  const map = new Map()
  for (const l of lines) {
    const key = l.level + shape(l.msg)
    const seen = map.get(key)
    if (seen) seen.n++
    else map.set(key, { key, level: l.level, msg: l.msg, n: 1, last: l.ts })
  }
  return [...map.values()].sort((a, b) => LEVELS.indexOf(a.level) - LEVELS.indexOf(b.level) || b.n - a.n).slice(0, limit)
}
