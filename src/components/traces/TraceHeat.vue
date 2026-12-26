<script setup>
import { computed, ref } from 'vue'
import { useElementSize } from '@/composables/useElementSize'
import { num } from '@/lib/format'
import { stamp } from '@/lib/time'
import { BUCKETS, spanText, tickText } from '@/lib/traces'
import { t } from '@/i18n'

// Duration map: time goes left to right, how long a request took goes bottom to top. A cell's color is the number of requests,
// the red in it is the share of errors. Dragging selects time, dragging upwards too also selects duration; double click clears the selection.
const props = defineProps({
  heat: { type: Object, default: null }, // { from, stepMs, bands (ms), cells: [[step, band, requests, with errors]] }
  start: { type: Number, required: true },
  end: { type: Number, required: true },
  from: { type: Number, default: null },
  to: { type: Number, default: null },
  min: { type: Number, default: 0 }, // ms
  max: { type: Number, default: 0 },
})
const emit = defineEmits(['select'])

const ROW = 10
const MIN_ROWS = 13
const GUTTER = 54
const box = ref(null)
const { width } = useElementSize(box)
const plot = computed(() => Math.max(0, width.value - GUTTER))

const cells = computed(() => props.heat?.cells ?? [])
/** Visible bands: the occupied ones and a little around, so the map does not shrink into a line */
const rows = computed(() => {
  const last = (props.heat?.bands.length ?? 65) - 1
  if (!cells.value.length) return { lo: 14, hi: 14 + MIN_ROWS - 1 }
  let lo = last
  let hi = 0
  for (const [, b] of cells.value) {
    lo = Math.min(lo, b)
    hi = Math.max(hi, b)
  }
  lo = Math.max(0, lo - 1)
  hi = Math.min(last, hi + 1)
  while (hi - lo + 1 < MIN_ROWS) {
    if (hi < last) hi++
    if (hi - lo + 1 < MIN_ROWS && lo > 0) lo--
  }
  return { lo, hi }
})
const height = computed(() => (rows.value.hi - rows.value.lo + 1) * ROW)
const cw = computed(() => plot.value / BUCKETS)
const yOf = (band) => (rows.value.hi - band) * ROW
const bandStart = (b) => props.heat?.bands[b] ?? 0

const most = computed(() => Math.max(1, ...cells.value.map((c) => c[2])))
const strength = (n) => 0.16 + 0.84 * (Math.log(n + 1) / Math.log(most.value + 1))
const drawn = computed(() =>
  cells.value.map(([i, b, n, bad]) => {
    const h = ROW - 1.5
    const red = bad ? Math.max(3, (bad / n) * h) : 0
    return { key: `${i}-${b}`, i, b, n, bad, x: GUTTER + i * cw.value + 0.75, y: yOf(b) + 0.75, h, red, w: Math.max(1, cw.value - 1.5), o: strength(n) }
  }),
)

// Labels: 1 ms, 10 ms, 100 ms… where that duration is on the map
const marks = computed(() => {
  const out = []
  for (let ms = 0.001; ms <= 1e7; ms *= 10) {
    const band = 2 * Math.log2(ms * 1000)
    if (band >= rows.value.lo && band <= rows.value.hi + 1) out.push({ y: height.value - (band - rows.value.lo) * ROW, text: tickText(Math.round(ms * 1e6)) })
  }
  return out
})
const ticks = computed(() => {
  const n = Math.max(2, Math.min(7, Math.floor(plot.value / 120)))
  return Array.from({ length: n + 1 }, (_, k) => ({ x: GUTTER + (k / n) * plot.value, text: stamp(props.start + ((props.end - props.start) * k) / n), edge: k === 0 ? 'start' : k === n ? 'end' : '' }))
})

const rowOf = (ms, up) => {
  const b = Math.max(rows.value.lo, Math.min(rows.value.hi + 1, 2 * Math.log2(Math.max(1e-9, ms * 1000))))
  return height.value - ((up ? Math.ceil(b - 0.01) : Math.floor(b + 0.01)) - rows.value.lo) * ROW
}
const sel = computed(() => {
  if (props.from == null && !props.min && !props.max) return null
  const span = props.end - props.start
  const x1 = props.from == null ? 0 : ((props.from - props.start) / span) * plot.value
  const x2 = props.to == null ? plot.value : ((props.to - props.start) / span) * plot.value
  const top = props.max ? rowOf(props.max, true) : 0
  const bottom = props.min ? rowOf(props.min, false) : height.value
  return { x: GUTTER + Math.max(0, x1), w: Math.max(2, Math.min(plot.value, x2) - Math.max(0, x1)), y: top, h: Math.max(2, bottom - top) }
})
const dim = (c) => sel.value && (c.x + c.w <= sel.value.x || c.x >= sel.value.x + sel.value.w || c.y + c.h <= sel.value.y || c.y >= sel.value.y + sel.value.h)

const hover = ref(null)
let drag = null
function at(e) {
  const r = box.value.getBoundingClientRect()
  return {
    i: Math.max(0, Math.min(BUCKETS - 1, Math.floor((e.clientX - r.left - GUTTER) / cw.value))),
    b: Math.max(rows.value.lo, Math.min(rows.value.hi, rows.value.hi - Math.floor((e.clientY - r.top) / ROW))),
  }
}
function onDown(e) {
  if (e.button !== 0) return
  const p = at(e)
  drag = { from: p, cur: p, touch: e.pointerType === 'touch' }
  if (!drag.touch) e.currentTarget.setPointerCapture(e.pointerId)
}
function onMove(e) {
  hover.value = at(e)
  if (!drag) return
  drag.cur = hover.value
  if (drag.cur.i !== drag.from.i || drag.cur.b !== drag.from.b) choose(drag.from, drag.cur)
}
function onUp() {
  const one = drag && cells.value.find((c) => c[0] === drag.from.i && c[1] === drag.from.b)
  if (drag && drag.cur.i === drag.from.i && drag.cur.b === drag.from.b && one) choose(drag.from, drag.from, true)
  drag = null
}
/** Dragging almost level: only time is needed, the duration stays any */
function choose(a, b, cell = false) {
  const step = (props.end - props.start) / BUCKETS
  const lengths = cell || Math.abs(a.b - b.b) > 1
  const [lo, hi] = [Math.min(a.b, b.b), Math.max(a.b, b.b)]
  emit('select', {
    from: props.start + Math.min(a.i, b.i) * step, to: props.start + (Math.max(a.i, b.i) + 1) * step,
    min: lengths && lo > rows.value.lo ? bandStart(lo) : 0, max: lengths && hi < rows.value.hi ? bandStart(hi + 1) : 0,
  })
}

const tip = computed(() => {
  if (!hover.value) return null
  const { i, b } = hover.value
  const c = cells.value.find((x) => x[0] === i && x[1] === b)
  if (!c) return null
  const step = (props.end - props.start) / BUCKETS
  return {
    left: Math.min(Math.max(GUTTER + (i + 0.5) * cw.value, 100), Math.max(100, width.value - 100)), top: yOf(b),
    when: `${stamp(props.start + i * step)} — ${stamp(props.start + (i + 1) * step)}`,
    length: `${spanText(bandStart(b) * 1e6)} — ${spanText(bandStart(b + 1) * 1e6)}`, n: c[2], bad: c[3],
  }
})
</script>

<template>
  <div class="heat">
    <div
      ref="box"
      class="heat__plot"
      :style="{ height: `${height}px` }"
      role="img"
      :aria-label="t('traces.heat.aria', { n: num(heat?.spans ?? 0) })"
      @pointerdown="onDown"
      @pointermove="onMove"
      @pointerup="onUp"
      @pointercancel="onUp"
      @pointerleave="hover = null"
      @dblclick="emit('select', null)"
    >
      <svg v-if="width" :width="width" :height="height" aria-hidden="true">
        <line v-for="m in marks" :key="m.y" :x1="GUTTER" :x2="width" :y1="m.y" :y2="m.y" class="heat__line" />
        <g v-for="c in drawn" :key="c.key" :class="{ 'is-dim': dim(c) }">
          <rect :x="c.x" :y="c.y" :width="c.w" :height="c.h" rx="2" class="heat__cell" :fill-opacity="c.o" />
          <rect v-if="c.red" :x="c.x" :y="c.y + c.h - c.red" :width="c.w" :height="c.red" rx="1.5" class="heat__bad" />
        </g>
        <rect v-if="sel" :x="sel.x" :y="sel.y" :width="sel.w" :height="sel.h" rx="3" class="heat__sel" />
      </svg>
      <span v-for="m in marks" :key="m.text" class="heat__mark tnum" :style="{ top: `${m.y}px` }">{{ m.text }}</span>
      <p v-if="heat && !cells.length" class="heat__none">{{ t('traces.heat.none') }}</p>
      <div v-if="tip" class="heat__tip" :style="{ left: `${tip.left}px`, top: `${tip.top - 6}px` }">
        <strong class="tnum">{{ tip.when }}</strong>
        <span class="tnum">{{ tip.length }}</span>
        <span class="tnum">{{ t('traces.heat.requests') }} <b>{{ num(tip.n) }}</b></span>
        <span v-if="tip.bad" class="tnum is-bad">{{ t('traces.heat.failed') }} <b>{{ num(tip.bad) }}</b></span>
      </div>
    </div>
    <div class="heat__x" aria-hidden="true">
      <span v-for="k in ticks" :key="k.x" :class="k.edge && `is-${k.edge}`" :style="{ left: `${k.x}px` }">{{ k.text }}</span>
    </div>
  </div>
</template>

<style scoped>
.heat__plot {
  position: relative;
  cursor: crosshair;
  user-select: none;
  touch-action: pan-y;
}

.heat__plot svg {
  position: absolute;
  inset: 0;
  overflow: visible;
}

.heat__line {
  stroke: var(--line-strong);
  stroke-opacity: 0.55;
}

.heat__cell {
  fill: var(--series-1);
}

.heat__bad {
  fill: var(--status-crit);
}

.is-dim {
  opacity: 0.25;
}

.heat__sel {
  fill: var(--color-ink-black);
  fill-opacity: 0.04;
  stroke: var(--color-ink-black);
  stroke-opacity: 0.4;
  pointer-events: none;
}

.heat__mark {
  position: absolute;
  left: 0;
  width: 46px;
  transform: translateY(-50%);
  font-size: 10.5px;
  text-align: right;
  white-space: nowrap;
  color: var(--color-ash-gray);
  pointer-events: none;
}

.heat__none {
  position: absolute;
  inset: 0 0 0 54px;
  display: grid;
  place-items: center;
  font-size: 13px;
  color: var(--color-ash-gray);
  pointer-events: none;
}

.heat__tip {
  position: absolute;
  z-index: 5;
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 170px;
  padding: 8px 10px;
  border-radius: 10px;
  font-size: 11.5px;
  color: var(--color-slate-gray);
  background: var(--color-paper-white);
  box-shadow: var(--shadow-float);
  transform: translate(-50%, -100%);
  pointer-events: none;
}

.heat__tip strong {
  font-weight: 500;
  color: var(--color-ink-black);
  white-space: nowrap;
}

.heat__tip span {
  display: flex;
  gap: 8px;
}

.heat__tip b {
  margin-left: auto;
  font-weight: 500;
  color: var(--color-ink-black);
}

.heat__tip .is-bad b {
  color: var(--crit-text);
}

.heat__x {
  position: relative;
  height: 18px;
  margin-top: 6px;
}

.heat__x span {
  position: absolute;
  transform: translateX(-50%);
  font-size: 11px;
  color: var(--color-ash-gray);
  white-space: nowrap;
}

.heat__x span.is-start {
  transform: none;
}

.heat__x span.is-end {
  transform: translateX(-100%);
}
</style>
