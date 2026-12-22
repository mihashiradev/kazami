<script setup>
import { computed, ref } from 'vue'
import { useElementSize } from '@/composables/useElementSize'
import { BUCKETS, LEVELS, LEVEL_LABEL } from '@/lib/logFields'
import { niceCeil } from '@/lib/chart'
import { num } from '@/lib/format'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// How many lines came in over time, by level. Dragging with the mouse selects a window,
// a click on a bar selects that bar's window, a double click clears the selection.
const props = defineProps({
  hist: { type: Array, required: true }, // [bucket][level]
  start: { type: Number, required: true },
  end: { type: Number, required: true },
  from: { type: Number, default: null },
  to: { type: Number, default: null },
  height: { type: Number, default: 112 },
  // Start of the examined part if the search hit the limit: to the left is not examined
  scannedFrom: { type: Number, default: null },
})
const emit = defineEmits(['select'])

const box = ref(null)
const { width } = useElementSize(box)
const hover = ref(null)
let drag = null

const bucketMs = computed(() => (props.end - props.start) / BUCKETS)
const totals = computed(() => props.hist.map((b) => b[0] + b[1] + b[2] + b[3]))
const max = computed(() => niceCeil(Math.max(1, ...totals.value)))
const bw = computed(() => width.value / BUCKETS)

// Errors go at the bottom, so they stay visible even with a large info stream
const ORDER = [0, 1, 2, 3]
const bars = computed(() =>
  props.hist.map((b, i) => {
    let y = props.height
    const parts = []
    for (const l of ORDER) {
      if (!b[l]) continue
      const h = Math.max(1, (b[l] / max.value) * (props.height - 4))
      y -= h
      parts.push({ l, y, h })
    }
    return { i, x: i * bw.value, parts }
  }),
)

const sel = computed(() => {
  if (props.from == null || props.to == null) return null
  const x1 = ((props.from - props.start) / (props.end - props.start)) * width.value
  const x2 = ((props.to - props.start) / (props.end - props.start)) * width.value
  return { x: Math.max(0, x1), w: Math.max(2, Math.min(width.value, x2) - Math.max(0, x1)) }
})

const unscanned = computed(() => {
  if (props.scannedFrom == null || props.scannedFrom <= props.start) return null
  return ((props.scannedFrom - props.start) / (props.end - props.start)) * width.value
})

const ticks = computed(() => {
  const n = Math.max(2, Math.min(7, Math.floor(width.value / 120)))
  return Array.from({ length: n + 1 }, (_, k) => {
    const ms = props.start + ((props.end - props.start) * k) / n
    return { x: (k / n) * width.value, text: stamp(ms), edge: k === 0 ? 'start' : k === n ? 'end' : '' }
  })
})

const idxAt = (e) => {
  const r = box.value.getBoundingClientRect()
  return Math.max(0, Math.min(BUCKETS - 1, Math.floor(((e.clientX - r.left) / r.width) * BUCKETS)))
}
const timeOf = (i) => props.start + i * bucketMs.value

function onDown(e) {
  if (e.button !== 0) return
  drag = { start: idxAt(e), cur: idxAt(e) }
  e.currentTarget.setPointerCapture(e.pointerId)
}
function onMove(e) {
  hover.value = idxAt(e)
  if (drag) drag.cur = hover.value
  if (drag && drag.cur !== drag.start) emitRange(drag.start, drag.cur)
}
function onUp() {
  if (drag && drag.cur === drag.start) emitRange(drag.start, drag.start)
  drag = null
}
function emitRange(a, b) {
  const lo = Math.min(a, b)
  const hi = Math.max(a, b)
  emit('select', { from: timeOf(lo), to: timeOf(hi + 1) })
}

const tip = computed(() => {
  const i = hover.value
  if (i == null) return null
  const b = props.hist[i]
  return {
    left: Math.min(Math.max(bars.value[i].x + bw.value / 2, 90), width.value - 90),
    title: `${stamp(timeOf(i))} — ${stamp(timeOf(i + 1))}`,
    rows: LEVELS.map((l, k) => ({ l, label: LEVEL_LABEL[l], n: b[k] })).filter((r) => r.n),
    total: totals.value[i],
  }
})
</script>

<template>
  <div class="log-hist">
    <div
      ref="box"
      class="log-hist__plot"
      :style="{ height: `${height}px` }"
      @pointerdown="onDown"
      @pointermove="onMove"
      @pointerup="onUp"
      @pointercancel="onUp"
      @pointerleave="hover = null"
      @dblclick="emit('select', null)"
    >
      <svg v-if="width" :width="width" :height="height" aria-hidden="true">
        <defs>
          <pattern id="log-hist-hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <line x1="0" y1="0" x2="0" y2="6" class="log-hist__hatch" />
          </pattern>
        </defs>
        <rect v-if="unscanned" :x="0" :y="0" :width="unscanned" :height="height" fill="url(#log-hist-hatch)" />
        <line :x1="0" :x2="width" :y1="height - 0.5" :y2="height - 0.5" class="log-hist__base" />
        <g v-for="b in bars" :key="b.i" :class="{ 'is-dim': sel && (b.x + bw <= sel.x || b.x >= sel.x + sel.w), 'is-hover': hover === b.i }">
          <rect
            v-for="p in b.parts"
            :key="p.l"
            :x="b.x + 1"
            :y="p.y"
            :width="Math.max(1, bw - 2)"
            :height="p.h"
            :class="`is-${LEVELS[p.l]}`"
            rx="1.5"
          />
        </g>
        <g v-if="sel" class="log-hist__sel">
          <rect :x="sel.x" :y="0" :width="sel.w" :height="height" />
        </g>
      </svg>
      <span class="log-hist__max tnum">{{ num(max) }}</span>
      <span v-if="unscanned > 120" class="log-hist__unscanned" :style="{ width: `${unscanned}px` }">{{ t('logs.hist.unscanned') }}</span>

      <div v-if="tip" class="log-hist__tip" :style="{ left: `${tip.left}px` }">
        <strong class="tnum">{{ tip.title }}</strong>
        <span v-for="r in tip.rows" :key="r.l" class="tnum"><i :class="`is-${r.l}`" />{{ r.label }} <b>{{ num(r.n) }}</b></span>
        <span v-if="!tip.rows.length">{{ t('logs.hist.noLines') }}</span>
      </div>
    </div>
    <div class="log-hist__x" aria-hidden="true">
      <span v-for="tk in ticks" :key="tk.x" :class="tk.edge && `is-${tk.edge}`" :style="{ left: `${tk.x}px` }">{{ tk.text }}</span>
    </div>
  </div>
</template>

<style scoped>
.log-hist__plot {
  position: relative;
  cursor: crosshair;
  user-select: none;
  touch-action: pan-y;
}

.log-hist__plot svg {
  position: absolute;
  inset: 0;
  overflow: visible;
}

.log-hist__base {
  stroke: var(--line-strong);
}

rect.is-error { fill: var(--status-crit); }
rect.is-warn { fill: var(--status-warn); }
rect.is-info { fill: var(--neutral); }
rect.is-debug { fill: var(--line-strong); }

g.is-dim rect {
  opacity: 0.3;
}

g.is-hover rect {
  filter: brightness(0.88);
}

.log-hist__sel rect {
  fill: var(--color-ink-black);
  fill-opacity: 0.05;
  stroke: var(--color-ink-black);
  stroke-opacity: 0.3;
  pointer-events: none;
}

.log-hist__hatch {
  stroke: var(--line-strong);
  stroke-width: 2;
}

.log-hist__unscanned {
  position: absolute;
  top: 50%;
  left: 0;
  transform: translateY(-50%);
  font-size: 11.5px;
  text-align: center;
  color: var(--color-ash-gray);
  pointer-events: none;
}

.log-hist__max {
  position: absolute;
  top: -2px;
  left: 0;
  padding: 0 4px;
  border-radius: 4px;
  font-size: 10.5px;
  color: var(--color-ash-gray);
  background: var(--surface-card-mist);
  pointer-events: none;
}

.log-hist__tip {
  position: absolute;
  bottom: calc(100% + 6px);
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
  transform: translateX(-50%);
  pointer-events: none;
}

.log-hist__tip strong {
  margin-bottom: 2px;
  font-weight: 500;
  color: var(--color-ink-black);
  white-space: nowrap;
}

.log-hist__tip span {
  display: flex;
  align-items: center;
  gap: 6px;
}

.log-hist__tip b {
  margin-left: auto;
  font-weight: 500;
  color: var(--color-ink-black);
}

.log-hist__tip i {
  width: 8px;
  height: 8px;
  border-radius: 2px;
}

i.is-error { background: var(--status-crit); }
i.is-warn { background: var(--status-warn); }
i.is-info { background: var(--neutral); }
i.is-debug { background: var(--line-strong); }

.log-hist__x {
  position: relative;
  height: 18px;
  margin-top: 6px;
}

.log-hist__x span {
  position: absolute;
  transform: translateX(-50%);
  font-size: 11px;
  color: var(--color-ash-gray);
  white-space: nowrap;
}

.log-hist__x span.is-start {
  transform: none;
}

.log-hist__x span.is-end {
  transform: translateX(-100%);
}
</style>
