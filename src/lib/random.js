// Deterministic "randomness" for demo data: the same result every time
// the page is opened, so that charts and logs do not jump between reloads.

/** FNV-1a: string → 32-bit number */
export function hash(str) {
  let h = 2166136261
  for (let i = 0; i < str.length; i++) {
    h ^= str.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

/** mulberry32: a generator of numbers 0…1 with a given seed */
export function seeded(seed) {
  let a = typeof seed === 'string' ? hash(seed) : seed
  return () => {
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

/** Noise -0.5…0.5, stable for a (key, index) pair */
export function noiseAt(key, i) {
  return seeded(hash(`${key}#${i}`))() - 0.5
}
