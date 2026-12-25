/** The largest value of the series, at least zero. With a loop: Math.max arguments cannot take the points of thousands of hosts */
export function peakOf(rows, of = (v) => v) {
  let top = 0
  for (const row of rows) for (const v of row) if (v != null && of(v) > top) top = of(v)
  return top
}

/** Splits points into continuous runs (null — a gap in the data). */
export function runs(points) {
  const out = []
  let cur = []
  for (const p of points) {
    if (p) cur.push(p)
    else if (cur.length) {
      out.push(cur)
      cur = []
    }
  }
  if (cur.length) out.push(cur)
  return out
}

/**
 * A smooth curve through the points (monotone cubic interpolation,
 * Fritsch — Carlson): the line does not "overshoot" the values.
 */
export function monotonePath(pts) {
  const n = pts.length
  if (!n) return ''
  if (n === 1) return `M${pts[0][0]},${pts[0][1]}h0.01` // a single point: a zero-length segment is drawn as a dot

  const dx = []
  const m = []
  for (let i = 0; i < n - 1; i++) {
    dx[i] = pts[i + 1][0] - pts[i][0]
    m[i] = (pts[i + 1][1] - pts[i][1]) / (dx[i] || 1)
  }

  const t = new Array(n)
  t[0] = m[0]
  t[n - 1] = m[n - 2]
  for (let i = 1; i < n - 1; i++) t[i] = m[i - 1] * m[i] <= 0 ? 0 : (m[i - 1] + m[i]) / 2

  for (let i = 0; i < n - 1; i++) {
    if (m[i] === 0) {
      t[i] = 0
      t[i + 1] = 0
      continue
    }
    const a = t[i] / m[i]
    const b = t[i + 1] / m[i]
    const s = a * a + b * b
    if (s > 9) {
      const k = 3 / Math.sqrt(s)
      t[i] = k * a * m[i]
      t[i + 1] = k * b * m[i]
    }
  }

  const r = (v) => Math.round(v * 100) / 100
  let d = `M${r(pts[0][0])},${r(pts[0][1])}`
  for (let i = 0; i < n - 1; i++) {
    const h = dx[i] / 3
    d += ` C${r(pts[i][0] + h)},${r(pts[i][1] + t[i] * h)} ${r(pts[i + 1][0] - h)},${r(pts[i + 1][1] - t[i + 1] * h)} ${r(pts[i + 1][0])},${r(pts[i + 1][1])}`
  }
  return d
}

/** X axis labels: as many as fit, anchored to the last point */
export function thinLabels(labels, { innerW, width, xAt, minGap = 64 }) {
  const n = labels.length
  const fit = Math.max(2, Math.floor(innerW / minGap))
  const step = Math.max(1, Math.ceil(n / fit))
  return labels
    .map((text, i) => ({ text, i, x: xAt(i) }))
    .filter((l) => (n - 1 - l.i) % step === 0)
    .map((l) => ({
      ...l,
      now: l.i === n - 1,
      edge: l.x < 26 ? 'start' : l.x > width - 30 ? 'end' : '',
    }))
}

/** A "nice" upper bound of the scale: 1, 2, 2.5, 5 × 10ⁿ */
export function niceCeil(v) {
  if (!(v > 0)) return 1
  const p = 10 ** Math.floor(Math.log10(v))
  const f = v / p
  const nice = f <= 1 ? 1 : f <= 2 ? 2 : f <= 2.5 ? 2.5 : f <= 5 ? 5 : 10
  return nice * p
}
