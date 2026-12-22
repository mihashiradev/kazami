<script setup>
import { computed, ref, useId } from 'vue'
import { useElementSize } from '@/composables/useElementSize'
import { useTweenedArray } from '@/composables/useTween'
import { useCrosshair } from '@/composables/useCrosshair'
import { useTimeSelection } from '@/composables/useTimeSelection'
import { monotonePath, niceCeil, runs, thinLabels } from '@/lib/chart'
import { num } from '@/lib/format'

// Chart with several series: lines or stacked areas (stacked),
// Y scale, threshold and a cursor shared across the page.
const props = defineProps({
  series: { type: Array, required: true }, // [{ name, values }]
  labels: { type: Array, default: () => [] },
  unit: { type: String, default: '' },
  decimals: { type: Number, default: 1 },
  stacked: { type: Boolean, default: false },
  max: { type: Number, default: null },
  threshold: { type: Object, default: null }, // { value, label }
  height: { type: Number, default: 170 },
  // Custom series colors (if there are more than five series); by default, the --series-* palette
  colors: { type: Array, default: null },
  // Fill under the lines: first is under the first only, all under every one, none is no fill
  fill: { type: String, default: 'first' },
})

const uid = useId()
const plot = ref(null)
const { width } = useElementSize(plot)
const hover = useCrosshair()
// Selecting a window by dragging the mouse, if the page supports it
const selection = useTimeSelection()
let drag = null

const PAD = { top: 12, right: 4, bottom: 2, left: 4 }
const count = computed(() => props.series[0]?.values.length ?? 0)

// Upper boundary of each series: for stacked, the running total
const tops = computed(() => {
  if (!props.stacked) return props.series.map((s) => s.values)
  const acc = []
  return props.series.map((s, k) =>
    s.values.map((v, i) => {
      if (v == null) return null
      acc[i] = (k === 0 ? 0 : acc[i] ?? 0) + v
      return acc[i]
    }),
  )
})

const domainMax = computed(() => {
  if (props.max) return props.max
  const peak = Math.max(0, ...tops.value.flat().filter((v) => v != null))
  const t = props.threshold?.value
  const withLimit = t != null && peak > t * 0.6 ? Math.max(peak, t * 1.05) : peak
  return niceCeil(withLimit * 1.1)
})

// We animate the position of points on the scale (0…1), as in AreaChart
const flat = computed(() => tops.value.flatMap((vals) => vals.map((v) => (v == null ? null : v / domainMax.value))))
const shown = useTweenedArray(flat)

const innerW = computed(() => Math.max(0, width.value - PAD.left - PAD.right))
const innerH = computed(() => props.height - PAD.top - PAD.bottom)
const xAt = (i) => PAD.left + (count.value > 1 ? (i / (count.value - 1)) * innerW.value : 0)
const yAt = (u) => PAD.top + (1 - u) * innerH.value
const baseY = computed(() => yAt(0))

const points = computed(() => {
  const n = count.value
  return props.series.map((_, k) =>
    Array.from({ length: n }, (_, i) => {
      const u = shown.value[k * n + i]
      return u == null ? null : [xAt(i), yAt(u)]
    }),
  )
})

// Continuous segments follow the first series (the series share gaps)
const spans = computed(() => {
  const out = []
  let start = null
  points.value[0]?.forEach((p, i, arr) => {
    if (p && start == null) start = i
    if ((!p || i === arr.length - 1) && start != null) {
      out.push([start, p ? i : i - 1])
      start = null
    }
  })
  return out
})

const reverse = (d) => d.replace(/^M/, 'L')

const layers = computed(() =>
  points.value.map((pts, k) => {
    const color = props.colors?.[k] ?? `var(--series-${(k % 5) + 1})`
    // Without stacking each series has its own gaps (topk, an "> 80" filter):
    // draw it by its own continuous segments
    if (!props.stacked) {
      const parts = runs(pts)
      const line = parts.map(monotonePath).join(' ')
      const area = parts
        .map((run) => `${monotonePath(run)} L${run.at(-1)[0]},${baseY.value} L${run[0][0]},${baseY.value} Z`)
        .join(' ')
      return { line, area, color }
    }
    let line = ''
    let area = ''
    for (const [a, b] of spans.value) {
      const upper = pts.slice(a, b + 1).filter(Boolean)
      if (!upper.length) continue
      line += ` ${monotonePath(upper)}`
      const lower =
        props.stacked && k > 0
          ? points.value[k - 1].slice(a, b + 1).filter(Boolean).reverse()
          : [
              [upper.at(-1)[0], baseY.value],
              [upper[0][0], baseY.value],
            ]
      area += ` ${monotonePath(upper)} ${reverse(monotonePath(lower))} Z`
    }
    return { line, area, color: props.colors?.[k] ?? `var(--series-${(k % 5) + 1})` }
  }),
)

// Decimal places of a scale label: small values (0.005/s) do not turn into "0.0"
const tickDecimals = (v) => (v === 0 ? 0 : v < 0.1 ? 3 : v < 1 ? 2 : v < 10 && !Number.isInteger(v) ? 1 : 0)

const yTicks = computed(() =>
  [0.5, 1].map((k) => ({
    y: yAt(k),
    text: num(domainMax.value * k, tickDecimals(domainMax.value * k)),
  })),
)
const gridLines = computed(() => [0.25, 0.5, 0.75, 1].map((k) => Math.round(yAt(k)) + 0.5))

const thresholdY = computed(() => {
  const v = props.threshold?.value
  return v != null && v <= domainMax.value ? yAt(v / domainMax.value) : null
})

function onPointer(e) {
  if (!plot.value || count.value < 2) return
  const rect = plot.value.getBoundingClientRect()
  const ratio = (e.clientX - rect.left - PAD.left) / innerW.value
  hover.value = Math.min(count.value - 1, Math.max(0, Math.round(ratio * (count.value - 1))))
}

function onDown(e) {
  onPointer(e)
  if (!selection || e.button !== 0 || e.pointerType !== 'mouse' || hover.value == null) return
  drag = { start: hover.value, moved: false }
  e.currentTarget.setPointerCapture(e.pointerId)
}

function onMove(e) {
  onPointer(e)
  if (!drag || hover.value == null) return
  if (hover.value !== drag.start) drag.moved = true
  if (drag.moved) selection.value = { a: Math.min(drag.start, hover.value), b: Math.max(drag.start, hover.value) }
}

function onUp() {
  // A simple click without dragging clears the selection
  if (drag && !drag.moved && selection) selection.value = null
  drag = null
}

const band = computed(() => {
  const r = selection?.value
  if (!r || r.b >= count.value) return null
  return { x: xAt(r.a), w: Math.max(2, xAt(r.b) - xAt(r.a)) }
})

const cross = computed(() => {
  const i = hover.value
  if (i == null || i >= count.value) return null
  return { x: xAt(i), dots: points.value.map((pts, k) => ({ p: pts[i], color: layers.value[k].color })) }
})

const xLabels = computed(() => thinLabels(props.labels, { innerW: innerW.value, width: width.value, xAt }))
</script>

<template>
  <div class="time-chart">
    <div
      ref="plot"
      class="time-chart__plot"
      :style="{ height: `${height}px` }"
      :class="{ 'is-selectable': selection }"
      @pointermove="onMove"
      @pointerdown="onDown"
      @pointerup="onUp"
      @pointercancel="onUp"
      @pointerleave="hover = null"
    >
      <svg v-if="width" :width="width" :height="height" aria-hidden="true">
        <g class="time-chart__grid">
          <line v-for="y in gridLines" :key="y" :x1="0" :x2="width" :y1="y" :y2="y" />
          <line :x1="0" :x2="width" :y1="baseY" :y2="baseY" class="is-base" />
        </g>
        <g v-for="(l, k) in layers" :key="`${uid}-${k}`" :style="{ color: l.color }">
          <path v-if="stacked || fill === 'all' || (fill === 'first' && k === 0)" :d="l.area" class="time-chart__area" :class="{ 'is-stacked': stacked, 'is-solo': series.length === 1 }" />
          <path :d="l.line" class="time-chart__line" />
        </g>
        <g v-if="band" class="time-chart__band">
          <rect :x="band.x" :y="0" :width="band.w" :height="height" />
          <line :x1="band.x" :x2="band.x" :y1="0" :y2="height" />
          <line :x1="band.x + band.w" :x2="band.x + band.w" :y1="0" :y2="height" />
        </g>
        <line v-if="thresholdY != null" :x1="0" :x2="width" :y1="thresholdY" :y2="thresholdY" class="time-chart__limit" />
        <g v-if="cross">
          <line :x1="cross.x" :x2="cross.x" :y1="0" :y2="height" class="time-chart__cross" />
          <template v-for="(d, k) in cross.dots" :key="k">
            <circle v-if="d.p" :cx="d.p[0]" :cy="d.p[1]" r="3.5" class="time-chart__dot" :style="{ color: d.color }" />
          </template>
        </g>
      </svg>

      <span v-for="t in yTicks" :key="t.y" class="time-chart__ytick tnum" :style="{ top: `${t.y}px` }">
        {{ t.text }}{{ unit && unit !== '%' ? '' : unit }}
      </span>
      <span v-if="thresholdY != null && threshold.label" class="time-chart__limit-label" :style="{ top: `${thresholdY}px` }">
        {{ threshold.label }}
      </span>
    </div>

    <div class="time-chart__x" aria-hidden="true">
      <span
        v-for="l in xLabels"
        :key="l.i"
        :class="[{ 'is-now': l.now }, l.edge && `is-${l.edge}`]"
        :style="{ left: `${l.x}px` }"
      >{{ l.text }}</span>
    </div>
  </div>
</template>

<style scoped>
.time-chart {
  min-width: 0;
}

.time-chart__plot {
  position: relative;
  touch-action: pan-y;
  cursor: crosshair;
}

.time-chart__plot.is-selectable {
  user-select: none;
}

.time-chart__band rect {
  fill: var(--color-ink-black);
  fill-opacity: 0.06;
}

.time-chart__band line {
  stroke: var(--color-ink-black);
  stroke-opacity: 0.35;
}

.time-chart__plot svg {
  position: absolute;
  inset: 0;
  overflow: visible;
}

.time-chart__grid line {
  stroke: var(--line);
  stroke-width: 1;
  stroke-dasharray: 2 4;
}

.time-chart__grid line.is-base {
  stroke: var(--line-strong);
  stroke-dasharray: none;
}

.time-chart__area {
  fill: currentColor;
  fill-opacity: 0.08;
}

.time-chart__area.is-solo {
  fill-opacity: 0.12;
}

.time-chart__area.is-stacked {
  fill-opacity: 0.28;
}

.time-chart__line {
  fill: none;
  stroke: currentColor;
  stroke-width: 1.6;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.time-chart__limit {
  stroke: var(--status-crit);
  stroke-opacity: 0.55;
  stroke-dasharray: 4 4;
}

.time-chart__limit-label {
  position: absolute;
  right: 0;
  transform: translateY(-100%);
  padding-bottom: 1px;
  font-size: 10.5px;
  color: var(--status-crit);
  pointer-events: none;
}

.time-chart__cross {
  stroke: var(--color-ink-black);
  stroke-opacity: 0.25;
  stroke-dasharray: 3 3;
}

.time-chart__dot {
  fill: currentColor;
  stroke: var(--surface-card-mist, #fff);
  stroke-width: 2;
}

.time-chart__ytick {
  position: absolute;
  left: 2px;
  transform: translateY(-50%);
  padding: 0 4px;
  border-radius: 4px;
  font-size: 10.5px;
  line-height: 14px;
  color: var(--color-ash-gray);
  background: var(--surface-card-mist, #f6f6f7);
  pointer-events: none;
}

.time-chart__x {
  position: relative;
  height: 20px;
  margin-top: 6px;
}

.time-chart__x span {
  position: absolute;
  top: 0;
  transform: translateX(-50%);
  font-size: 11px;
  line-height: 18px;
  color: var(--color-ash-gray);
  white-space: nowrap;
}

.time-chart__x span.is-start {
  transform: none;
}

.time-chart__x span.is-end {
  transform: translateX(-100%);
}

.time-chart__x span.is-now {
  padding: 0 6px;
  border: 1px solid currentColor;
  border-radius: 9999px;
  line-height: 16px;
  color: var(--color-ink-black);
}
</style>
