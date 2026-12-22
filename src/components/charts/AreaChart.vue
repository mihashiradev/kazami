<script setup>
import { computed, ref, useId } from 'vue'
import { useElementSize } from '@/composables/useElementSize'
import { useTweenedArray } from '@/composables/useTween'
import { monotonePath, runs } from '@/lib/chart'
import { t } from '@/i18n'

// Smooth filled chart: animates transitions between data,
// shows a crosshair and a tooltip on hover or touch.
const props = defineProps({
  values: { type: Array, required: true },
  labels: { type: Array, default: () => [] },
  tipLabels: { type: Array, default: null },
  format: { type: Function, default: (v) => String(v) },
  height: { type: Number, default: 160 },
  floor: { type: Number, default: 0 },
  ceil: { type: Number, default: null },
  grid: { type: Boolean, default: true },
  // A fixed [min, max] scale is fairer for percentages than autoscaling
  domain: { type: Array, default: null },
  // Dashed threshold line: { value, label }
  threshold: { type: Object, default: null },
  // Stretch the chart to the full available height of the parent (height is the minimum)
  fill: { type: Boolean, default: false },
})

const gradientId = `area-${useId()}`
const plot = ref(null)
const { width, height: plotHeight } = useElementSize(plot)
const H = computed(() => (props.fill ? Math.max(props.height, Math.floor(plotHeight.value)) : props.height))
const PAD = { top: 14, right: 8, bottom: 2, left: 8 }

const domain = computed(() => {
  if (props.domain) return props.domain
  const v = props.values.filter((x) => x != null)
  if (!v.length) return [0, 1]
  const min = Math.min(...v)
  const max = Math.max(...v)
  const range = max - min || Math.max(Math.abs(max) * 0.1, 1)
  let lo = min - range * 0.9
  let hi = max + range * 0.35
  if (props.floor != null) lo = Math.max(props.floor, lo)
  if (props.ceil != null) hi = Math.min(props.ceil, hi)
  if (hi <= lo) hi = lo + 1
  return [lo, hi]
})

// We animate not the values themselves but their position on the scale (0…1). Otherwise, when a parameter
// changes, the scale switches instantly while the old values are still flying to the new ones,
// and the line jumps outside the chart for a moment.
const toUnit = (v) => {
  const [lo, hi] = domain.value
  return (v - lo) / (hi - lo)
}
const shown = useTweenedArray(computed(() => props.values.map((v) => (v == null ? null : toUnit(v)))))
const limitUnit = useTweenedArray(
  computed(() => {
    const v = props.threshold?.value
    const [lo, hi] = domain.value
    return [v != null && v >= lo && v <= hi ? toUnit(v) : null]
  }),
)

const count = computed(() => shown.value.length)
const innerW = computed(() => Math.max(0, width.value - PAD.left - PAD.right))
const innerH = computed(() => H.value - PAD.top - PAD.bottom)

const xAt = (i) => PAD.left + (count.value > 1 ? (i / (count.value - 1)) * innerW.value : innerW.value / 2)
const yAt = (u) => PAD.top + (1 - u) * innerH.value

const points = computed(() => shown.value.map((v, i) => (v == null ? null : [xAt(i), yAt(v)])))
const segments = computed(() => runs(points.value))
const linePath = computed(() => segments.value.map(monotonePath).join(' '))
const areaPath = computed(() =>
  segments.value
    .map((s) => `${monotonePath(s)} L${s.at(-1)[0]},${H.value} L${s[0][0]},${H.value} Z`)
    .join(' '),
)
const lastPoint = computed(() => points.value.findLast((p) => p) ?? null)
const thresholdY = computed(() =>
  props.threshold && limitUnit.value[0] != null ? yAt(limitUnit.value[0]) : null,
)
const gridLines = computed(() => [0.25, 0.6, 0.95].map((k) => PAD.top + innerH.value * (1 - k) + 0.5))

// ——— Hover ———
const hover = ref(null)
function onPointer(e) {
  if (!plot.value || count.value < 2) return
  const rect = plot.value.getBoundingClientRect()
  const ratio = (e.clientX - rect.left - PAD.left) / innerW.value
  hover.value = Math.min(count.value - 1, Math.max(0, Math.round(ratio * (count.value - 1))))
}

const tip = computed(() => {
  const i = hover.value
  if (i == null) return null
  const p = points.value[i]
  const value = props.values[i]
  return {
    x: xAt(i),
    y: p ? p[1] : null,
    label: (props.tipLabels ?? props.labels)[i],
    text: value == null ? t('charts.noData') : props.format(value),
    flip: xAt(i) > width.value * 0.62,
  }
})

// ——— X axis labels: as many as fit ———
const xLabels = computed(() => {
  const n = count.value
  const fit = Math.max(2, Math.floor(innerW.value / 64))
  const step = Math.max(1, Math.ceil(n / fit))
  return props.labels
    .map((text, i) => ({ text, i, x: xAt(i) }))
    .filter((l) => (n - 1 - l.i) % step === 0)
    .map((l) => ({
      ...l,
      now: l.i === n - 1,
      edge: l.x < 26 ? 'start' : l.x > width.value - 30 ? 'end' : '',
    }))
})
</script>

<template>
  <div class="area-chart" :class="{ 'is-fill': fill }">
    <div
      ref="plot"
      class="area-chart__plot"
      :style="fill ? { minHeight: `${height}px` } : { height: `${height}px` }"
      @pointermove="onPointer"
      @pointerdown="onPointer"
      @pointerleave="hover = null"
    >
      <svg v-if="width" :width="width" :height="H" :viewBox="`0 0 ${width} ${H}`" aria-hidden="true">
        <defs>
          <linearGradient :id="gradientId" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stop-color="currentColor" stop-opacity="0.2" />
            <stop offset="100%" stop-color="currentColor" stop-opacity="0" />
          </linearGradient>
        </defs>
        <g v-if="grid" class="area-chart__grid">
          <line v-for="(y, k) in gridLines" :key="k" :x1="0" :x2="width" :y1="y" :y2="y" />
        </g>
        <g v-if="thresholdY != null" class="area-chart__limit">
          <line :x1="0" :x2="width" :y1="thresholdY" :y2="thresholdY" />
        </g>
        <path :d="areaPath" :fill="`url(#${gradientId})`" />
        <path :d="linePath" class="area-chart__line" />
        <template v-if="tip">
          <line :x1="tip.x" :x2="tip.x" :y1="4" :y2="H" class="area-chart__cross" />
          <circle v-if="tip.y != null" :cx="tip.x" :cy="tip.y" r="4.5" class="area-chart__dot" />
        </template>
        <circle v-else-if="lastPoint" :cx="lastPoint[0]" :cy="lastPoint[1]" r="4" class="area-chart__dot" />
      </svg>

      <span v-if="thresholdY != null" class="area-chart__limit-label" :style="{ top: `${thresholdY}px` }">{{ threshold.label }}</span>

      <Transition name="area-tip">
        <div
          v-if="tip"
          class="area-chart__tip"
          :class="{ 'is-flip': tip.flip }"
          :style="{ left: `${tip.x}px` }"
        >
          <span>{{ tip.label }}</span>
          <strong class="tnum">{{ tip.text }}</strong>
        </div>
      </Transition>
    </div>

    <div class="area-chart__x" aria-hidden="true">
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
.area-chart {
  color: var(--chart-color, var(--t-accent, var(--color-ink-black)));
  min-width: 0;
}

.area-chart__plot {
  position: relative;
  touch-action: pan-y;
  cursor: crosshair;
}

.area-chart__plot svg {
  display: block;
  overflow: visible;
}

.area-chart.is-fill {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.is-fill .area-chart__plot {
  flex: 1;
}

/* The SVG must not stretch the container, otherwise the chart cannot shrink */
.is-fill .area-chart__plot svg {
  position: absolute;
  inset: 0;
}

.area-chart__grid line {
  stroke: var(--t-line, var(--line));
  stroke-width: 1;
}

.area-chart__limit line {
  stroke: var(--status-crit);
  stroke-opacity: 0.55;
  stroke-width: 1;
  stroke-dasharray: 4 4;
}

.area-chart__limit-label {
  position: absolute;
  right: 0;
  transform: translateY(-100%);
  padding-bottom: 2px;
  font-size: 10.5px;
  color: var(--status-crit);
  pointer-events: none;
}

.area-chart__line {
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.area-chart__cross {
  stroke: currentColor;
  stroke-opacity: 0.35;
  stroke-width: 1;
  stroke-dasharray: 3 3;
}

.area-chart__dot {
  fill: currentColor;
  stroke: var(--t-bg, var(--color-paper-white));
  stroke-width: 2.5;
}

.area-chart__tip {
  position: absolute;
  top: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
  padding: 6px 10px;
  border-radius: 10px;
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle);
  font-size: 11.5px;
  color: var(--color-slate-gray);
  white-space: nowrap;
  pointer-events: none;
  transform: translateX(12px);
  z-index: 2;
}

.area-chart__tip.is-flip {
  transform: translateX(calc(-100% - 12px));
}

.area-chart__tip strong {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-ink-black);
}

.area-tip-enter-active,
.area-tip-leave-active {
  transition: opacity 0.12s ease;
}

.area-tip-enter-from,
.area-tip-leave-to {
  opacity: 0;
}

.area-chart__x {
  position: relative;
  height: 22px;
  margin-top: 6px;
}

.area-chart__x span {
  position: absolute;
  top: 0;
  transform: translateX(-50%);
  font-size: 11px;
  line-height: 20px;
  color: var(--t-mid, var(--color-ash-gray));
  white-space: nowrap;
}

.area-chart__x span.is-start {
  transform: none;
}

.area-chart__x span.is-end {
  transform: translateX(-100%);
}

.area-chart__x span.is-now {
  padding: 0 6px;
  line-height: 18px;
  border: 1px solid currentColor;
  border-radius: 9999px;
  color: var(--t-ink, var(--color-ink-black));
}
</style>
