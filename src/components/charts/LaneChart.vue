<script setup>
import { computed, ref, useId } from 'vue'
import { useElementSize } from '@/composables/useElementSize'
import { usePlotPointer } from '@/composables/usePlotPointer'
import { runs } from '@/lib/chart'
import { bytesMb, num } from '@/lib/format'
import { indexOf } from '@/lib/lanes'

// Lane: a chart on its own soft backing but without a time axis: the panel draws it, one for all lanes.
// A line, stacked areas, bars (kind: bars) or a pair of series on both sides of zero (kind: mirror).
const props = defineProps({
  lane: { type: Object, required: true }, // { series, kind, stacked, prev, threshold, min, max, unit, decimals, bytes, colors }
  // A failure that is still going on: { x: fraction of the width, tone }
  incident: { type: Object, default: null },
  // Time points in the panel. Bars may have their own, sparser grid
  count: { type: Number, required: true },
  height: { type: Number, default: 84 },
})

const PAD = { top: 11, bottom: 0 }
const uid = useId()
const plot = ref(null)
const { width } = useElementSize(plot)
const count = computed(() => props.count)
const size = computed(() => props.lane.series[0]?.values.length ?? 0)
const { hover, selection, on } = usePlotPointer({ plot, count, width })
const inside = ref(false) // the tooltip is needed only on the lane under the mouse

const mirror = computed(() => props.lane.kind === 'mirror')
const bars = computed(() => props.lane.kind === 'bars')
const color = (k) => props.lane.colors?.[k] ?? `var(--series-${(k % 5) + 1})`

// Top of each series: for stacked ones, the sum with the previous
const tops = computed(() => {
  if (!props.lane.stacked) return props.lane.series.map((s) => s.values)
  const acc = Array(size.value).fill(0)
  return props.lane.series.map((s) => s.values.map((v, i) => (v == null ? null : (acc[i] += v))))
})

// ——— Scale ———
const STEPS = [1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10]
function ceil(v) {
  if (!(v > 0)) return 1
  const p = 10 ** Math.floor(Math.log10(v))
  return STEPS.find((s) => s * p >= v * 0.999) * p
}
const low = computed(() => props.lane.min ?? 0)
const high = computed(() => {
  if (props.lane.max) return props.lane.max
  const peak = Math.max(0, ...tops.value.flat(), ...(props.lane.prev ?? []))
  const limit = props.lane.threshold?.value
  // The limit enters the scale when it is not far away
  return limit != null && peak > limit * 0.5 ? Math.max(limit * 1.08, peak) : ceil(peak * 1.04)
})
const mid = computed(() => (mirror.value ? props.height / 2 : props.height - PAD.bottom))
const span = computed(() => mid.value - PAD.top)
const xAt = (i) => (count.value > 1 ? (i / (count.value - 1)) * width.value : 0)
const own = computed(() => size.value !== count.value) // bars on their own grid
const barAt = (i) => (own.value ? ((i + 0.5) / size.value) * width.value : xAt(i))
const yAt = (v, dir = 1) => mid.value - (Math.max(0, v - low.value) / (high.value - low.value)) * span.value * dir

// ——— Shapes ———
const r = (v) => Math.round(v * 10) / 10
// A lone point between gaps is visible too
const path = (pts) => (pts.length === 1 ? `M${r(pts[0][0] - 1)},${r(pts[0][1])}h2` : pts.map(([x, y], i) => `${i ? 'L' : 'M'}${r(x)},${r(y)}`).join(''))
const dots = (values, dir) => values.map((v, i) => (v == null ? null : [xAt(i), yAt(v, dir)]))
const line = (values, dir) => runs(dots(values, dir)).map(path).join('')

const layers = computed(() =>
  tops.value.map((values, k) => {
    const dir = mirror.value && k ? -1 : 1
    const under = props.lane.stacked && k ? tops.value[k - 1] : null
    const area = runs(values.map((v, i) => (v == null ? null : [xAt(i), yAt(v, dir), under ? yAt(under[i] ?? 0) : mid.value])))
      .filter((run) => run.length > 1)
      .map((run) => `${path(run)}${[...run].reverse().map(([x, , y]) => `L${r(x)},${r(y)}`).join('')}Z`)
      .join('')
    return { color: color(k), line: line(values, dir), area }
  }),
)

const columns = computed(() => {
  if (!bars.value) return []
  const w = Math.max(1, (width.value / size.value) * 0.62)
  return props.lane.series.map((s, k) => ({
    color: color(k),
    d: s.values
      .map((v, i) => {
        if (!v) return ''
        const top = yAt(tops.value[k][i])
        const h = Math.max(1, yAt(tops.value[k][i] - v) - top)
        const x = Math.min(width.value - w, Math.max(0, barAt(i) - w / 2))
        return `M${r(x)},${r(top)}h${r(w)}v${r(h)}h${r(-w)}Z`
      })
      .join(''),
  }))
})

const prevLine = computed(() => (props.lane.prev ? line(props.lane.prev, 1) : ''))
const limitY = computed(() => {
  const v = props.lane.threshold?.value
  return v != null && v <= high.value ? yAt(v) : null
})

// ——— Labels ———
const text = (v) => (props.lane.bytes ? bytesMb(v) : num(v, v < 10 && !Number.isInteger(v) ? 1 : 0))
const scale = computed(() => [
  // Next to the limit label the top of the scale is not needed
  ...(limitY.value != null && limitY.value < PAD.top + 14 ? [{ y: limitY.value, text: text(props.lane.threshold.value), limit: true }] : [{ y: PAD.top, text: text(high.value) }]),
  { y: props.height - PAD.top + 3, text: text(mirror.value ? high.value : low.value) },
])

const at = computed(() => (hover.value != null && hover.value < count.value ? hover.value : null))
const band = computed(() => {
  const s = selection?.value
  return s && s.b < count.value ? { x: xAt(s.a), w: Math.max(2, xAt(s.b) - xAt(s.a)) } : null
})
const tip = computed(() => {
  const i = at.value == null ? null : indexOf(props.lane, at.value, count.value)
  if (i == null || !inside.value || mirror.value || props.lane.series.length < 2) return null
  const rows = props.lane.series.map((s, k) => ({ name: s.name, color: color(k), value: s.values[i] == null ? '—' : props.lane.bytes ? bytesMb(s.values[i]) : num(s.values[i], props.lane.decimals) }))
  return { x: xAt(at.value), left: xAt(at.value) > width.value / 2, rows }
})
</script>

<template>
  <div class="lane" :style="{ height: `${height}px` }">
    <div ref="plot" class="lane__plot" :class="{ 'is-selectable': selection }" v-on="on" @pointerenter="inside = true" @pointerout="inside = false" @pointerover="inside = true">
      <svg v-if="width" :width="width" :height="height" aria-hidden="true">
        <rect v-if="incident" :x="incident.x * width" y="0" :width="(1 - incident.x) * width" :height="height" class="lane__incident" :class="`is-${incident.tone}`" />
        <line v-if="mirror" x1="0" :x2="width" :y1="Math.round(mid) + 0.5" :y2="Math.round(mid) + 0.5" class="lane__base" />

        <template v-if="bars"><path v-for="(c, k) in columns" :key="k" :d="c.d" :style="{ fill: c.color }" /></template>
        <template v-else>
          <g v-for="(l, k) in layers" :key="k" :style="{ color: l.color }">
            <path v-if="lane.stacked || mirror || k === 0" :d="l.area" class="lane__area" :class="{ 'is-stacked': lane.stacked }" />
            <path :d="l.line" class="lane__line" />
          </g>
        </template>

        <path v-if="prevLine" :d="prevLine" class="lane__prev" />
        <template v-if="limitY != null">
          <line x1="0" :x2="width" :y1="limitY" :y2="limitY" class="lane__limit" />
          <clipPath :id="`${uid}-over`"><rect x="0" y="0" :width="width" :height="limitY" /></clipPath>
          <path v-if="layers[0] && !bars" :d="layers[0].line" class="lane__line is-over" :clip-path="`url(#${uid}-over)`" />
        </template>

        <rect v-if="band" :x="band.x" y="0" :width="band.w" :height="height" class="lane__band" />
        <template v-if="at != null && !bars">
          <template v-for="(values, k) in tops" :key="k">
            <circle v-if="values[at] != null" :cx="xAt(at)" :cy="yAt(values[at], mirror && k ? -1 : 1)" r="3" class="lane__dot" :style="{ color: color(k) }" />
          </template>
        </template>
      </svg>
      <i v-if="at != null" class="lane__cross" :style="{ left: `${xAt(at)}px` }" />

      <ul v-if="tip" class="lane__tip" :class="{ 'is-left': tip.left }" :style="{ left: `${tip.x}px` }">
        <li v-for="row in tip.rows" :key="row.name"><i :style="{ background: row.color }" /><span>{{ row.name }}</span><b class="tnum">{{ row.value }}</b></li>
      </ul>
    </div>

    <div class="lane__scale tnum" aria-hidden="true">
      <span v-for="s in scale" :key="s.y" :class="{ 'is-limit': s.limit }" :style="{ top: `${s.y}px` }">{{ s.text }}</span>
    </div>
  </div>
</template>

<style scoped>
.lane {
  display: grid;
  grid-template-columns: minmax(0, 1fr) var(--scale, 58px);
  min-width: 0;
}

.lane__plot {
  position: relative;
  min-width: 0;
  touch-action: pan-y;
  cursor: crosshair;
}

.lane__plot.is-selectable {
  user-select: none;
}

.lane__plot svg {
  position: absolute;
  inset: 0;
  border-radius: 8px;
  background: color-mix(in srgb, var(--color-paper-white) 62%, transparent);
}

.lane__base {
  stroke: var(--line-strong);
}

.lane__area {
  fill: currentColor;
  fill-opacity: 0.14;
}

.lane__area.is-stacked {
  fill-opacity: 0.32;
}

.lane__line {
  fill: none;
  stroke: currentColor;
  stroke-width: 1.5;
  stroke-linejoin: round;
}

.lane__line.is-over {
  stroke: var(--status-crit);
}

.lane__prev {
  fill: none;
  stroke: var(--color-slate-gray);
  stroke-width: 1.2;
  stroke-dasharray: 2 4;
  stroke-linecap: round;
}

.lane__limit {
  stroke: var(--status-crit);
  stroke-opacity: 0.6;
}

.lane__incident {
  fill-opacity: 0.09;
}

.lane__incident.is-crit {
  fill: var(--status-crit);
}

.lane__incident.is-warn {
  fill: var(--status-warn);
}

.lane__band {
  fill: var(--color-ink-black);
  fill-opacity: 0.08;
}

/* The cursor runs through the gaps too: lanes are separate, but the moment is one */
.lane__cross {
  position: absolute;
  top: calc(var(--gap, 0px) / -2);
  bottom: calc(var(--gap, 0px) / -2);
  width: 1px;
  background: var(--color-ink-black);
  opacity: 0.35;
  pointer-events: none;
}

.lane__dot {
  fill: currentColor;
  stroke: var(--surface-card-mist);
  stroke-width: 1.5;
}

.lane__scale {
  position: relative;
  font-size: 11px;
  color: var(--color-ash-gray);
}

.lane__scale span {
  position: absolute;
  left: 8px;
  transform: translateY(-50%);
  white-space: nowrap;
}

.lane__scale .is-limit {
  color: var(--crit-text);
}

.lane__tip {
  position: absolute;
  top: 6px;
  z-index: 3;
  display: grid;
  gap: 3px;
  min-width: 130px;
  margin-left: 12px;
  padding: 8px 11px;
  border-radius: 10px;
  font-size: 12px;
  background: var(--color-paper-white);
  box-shadow: var(--shadow-float);
  pointer-events: none;
}

.lane__tip.is-left {
  margin-left: -12px;
  transform: translateX(-100%);
}

.lane__tip li {
  display: flex;
  align-items: center;
  gap: 7px;
  white-space: nowrap;
}

.lane__tip i {
  width: 8px;
  height: 8px;
  border-radius: 2px;
}

.lane__tip span {
  flex: 1;
  color: var(--color-slate-gray);
}

.lane__tip b {
  font-weight: 500;
}
</style>
