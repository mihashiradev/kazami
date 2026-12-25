/**
 * v-columns="width": lay out cards in two columns of equal height if the container is at least this wide.
 * The order inside a column is as in the markup; the cards of the shorter column share the height difference.
 * .is-full — full width; a card with nobody to stand next to — too.
 * Cards do not move to the other column after the person's first action: otherwise they would run from under their hand
 */
const GAP = 12
const OFFSET = 40 // by this many px it must get more even for cards to go out of sequence

/** Which cards to put in the second column: a bit mask. The first card is always on the left */
export function splitColumns(heights, gap = GAP) {
  let best = { mask: 0, cost: Infinity }
  for (let mask = 0; mask < 2 ** heights.length; mask += 2) {
    let left = 0
    let right = 0
    let jumps = 0
    heights.forEach((h, i) => {
      const side = (mask >> i) & 1
      if (side) right += h + gap
      else left += h + gap
      if (i && side !== ((mask >> (i - 1)) & 1)) jumps++
    })
    const cost = Math.abs(left - right) + Math.max(0, jumps - 1) * OFFSET
    if (cost < best.cost) best = { mask, cost }
  }
  return best.mask
}

const states = new WeakMap()

function clear(card) {
  card.style.gridColumn = card.style.gridRow = card.style.minHeight = ''
}

function layout(el) {
  const state = states.get(el)
  const cards = [...el.children].filter((c) => getComputedStyle(c).display !== 'none')
  cards.forEach(clear)
  const on = el.clientWidth >= state.min
  el.classList.toggle('is-columns', on)
  if (!on) return
  const rows = []
  for (const card of cards) {
    if (card.classList.contains('is-full')) rows.push([card])
    else if (rows.at(-1)?.open) rows.at(-1).push(card)
    else rows.push(Object.assign([card], { open: true }))
  }
  let top = 1
  const put = (card, column, height) => {
    card.style.gridColumn = column
    card.style.gridRow = `${top} / span ${height + GAP}`
  }
  rows.forEach((row, n) => {
    if (row.length === 1) {
      const height = measure(row[0], '1 / -1')
      put(row[0], '1 / -1', height)
      top += height + GAP
      return
    }
    const heights = row.map((c) => measure(c, '1'))
    const key = `${n}:${row.length}`
    if (!state.touched || !state.masks.has(key)) state.masks.set(key, splitColumns(heights))
    const mask = state.masks.get(key)
    const sides = [0, 1].map((side) => row.map((_, i) => i).filter((i) => ((mask >> i) & 1) === side))
    const sums = sides.map((side) => side.reduce((s, i) => s + heights[i] + GAP, 0))
    const all = Math.max(...sums)
    const start = top
    sides.forEach((side, c) => {
      top = start
      let spare = all - sums[c]
      side.forEach((i, n) => {
        const extra = Math.floor(spare / (side.length - n))
        spare -= extra
        const height = heights[i] + extra
        row[i].style.minHeight = `${height}px`
        put(row[i], String(c + 1), height)
        top += height + GAP
      })
    })
    top = start + all
  })
}

/** A card's own height in a column */
function measure(card, column) {
  card.style.gridColumn = column
  return Math.ceil(card.getBoundingClientRect().height)
}

export const vColumns = {
  mounted(el, { value }) {
    const state = { min: value, masks: new Map(), touched: false }
    states.set(el, state)
    const watch = () => [...el.children].forEach((c) => state.sizes.observe(c))
    state.touch = () => (state.touched = true)
    el.addEventListener('pointerdown', state.touch, true)
    el.addEventListener('keydown', state.touch, true)
    let width = el.clientWidth
    state.sizes = new ResizeObserver(() => {
      if (el.clientWidth !== width) {
        width = el.clientWidth
        state.masks.clear()
      }
      layout(el)
    })
    state.sizes.observe(el)
    state.nodes = new MutationObserver(() => {
      watch()
      layout(el)
    })
    state.nodes.observe(el, { childList: true, subtree: true })
    watch()
    layout(el)
  },
  beforeUnmount(el) {
    const state = states.get(el)
    state.sizes.disconnect()
    state.nodes.disconnect()
    el.removeEventListener('pointerdown', state.touch, true)
    el.removeEventListener('keydown', state.touch, true)
  },
}
