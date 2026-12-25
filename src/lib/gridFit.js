/**
 * How many columns to make so that the last row is fuller: { cols, free }, free cells stay empty.
 * tail: something will fill the remainder, so a few cards are not stretched. max is how many times
 * wider than min a card may get. null means the width is not known yet
 */
export function gridFit({ width, count, min, gap = 12, tail = false, max = 1.7 }) {
  if (!width || !count) return null
  const most = Math.max(1, Math.floor((width + gap) / (min + gap)))
  const wide = (cols) => (width - gap * (cols - 1)) / cols
  if (count < most) {
    if (!tail) return (max > 1.7 || wide(count) <= min * 2.5) ? { cols: count, free: 0 } : { cols: most, free: most - count }
    // A single card: three columns, not six, otherwise it gets lost next to a wide tile
    const roomy = Math.max(3, count + 1)
    const cols = roomy < most && wide(roomy) <= min * 2.2 ? roomy : most
    return { cols, free: cols - count }
  }
  // A card twice as wide as needed looks empty, so we do not go far from the densest grid
  let best = null
  for (let cols = most; cols >= 1 && (cols === most || wide(cols) <= min * max); cols--) {
    const free = (cols - (count % cols)) % cols
    if (!best || free < best.free) best = { cols, free }
  }
  return best
}
