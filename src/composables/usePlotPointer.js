import { useCrosshair } from './useCrosshair'
import { useTimeSelection } from './useTimeSelection'

/**
 * Mouse on a chart: the cursor is shared across the page, dragging selects a time window
 * (if the page supports it), a click without dragging clears the selection.
 * plot — the chart element, count — the number of points, left and width — where the points lie horizontally.
 * Handlers are attached to the whole chart: v-on="on"
 */
export function usePlotPointer({ plot, count, left = 0, width }) {
  const hover = useCrosshair()
  const selection = useTimeSelection()
  let drag = null

  function point(e) {
    if (!plot.value || count.value < 2) return
    const ratio = (e.clientX - plot.value.getBoundingClientRect().left - left) / width.value
    hover.value = Math.min(count.value - 1, Math.max(0, Math.round(ratio * (count.value - 1))))
  }
  function down(e) {
    point(e)
    if (!selection || e.button !== 0 || e.pointerType !== 'mouse' || hover.value == null) return
    drag = { start: hover.value, moved: false }
    e.currentTarget.setPointerCapture(e.pointerId)
  }
  function move(e) {
    point(e)
    if (!drag || hover.value == null) return
    if (hover.value !== drag.start) drag.moved = true
    if (drag.moved) selection.value = { a: Math.min(drag.start, hover.value), b: Math.max(drag.start, hover.value) }
  }
  function up() {
    if (drag && !drag.moved && selection) selection.value = null
    drag = null
  }

  return {
    hover,
    selection,
    on: { pointermove: move, pointerdown: down, pointerup: up, pointercancel: up, pointerleave: () => (hover.value = null) },
  }
}
