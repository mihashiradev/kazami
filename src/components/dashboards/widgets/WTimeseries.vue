<script setup>
import { computed, ref } from 'vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import { provideCrosshair } from '@/composables/useCrosshair'
import { useElementSize } from '@/composables/useElementSize'
import { niceCeil, peakOf } from '@/lib/chart'
import { fmt, reduce } from '@/lib/dashboards/widgets'
import { axisLabels } from '@/lib/time'
import { t } from '@/i18n'

// Time chart: lines, areas, stacking or bars.
const props = defineProps({
  data: { type: Object, required: true },
  options: { type: Object, default: () => ({}) },
  height: { type: Number, default: 200 },
})

const hover = provideCrosshair()
const box = ref(null)
const { width } = useElementSize(box)
const style = computed(() => props.options.style ?? 'line')
const showLegend = computed(() => props.options.legend !== false && props.data.series.length > 0)
// The chart holds twenty series, the most prominent ones
const MOST = 20
const series = computed(() => {
  const all = props.data.series
  if (all.length <= MOST) return all
  const mean = new Map(all.map((s) => [s, reduce(s.values, 'avg') ?? -Infinity]))
  const top = new Set([...all].sort((a, b) => mean.get(b) - mean.get(a)).slice(0, MOST))
  return all.filter((s) => top.has(s))
})

const axis = computed(() => axisLabels(props.data.times))

// How many lines the legend will take: marker, name, value and padding, by the width of each series
const legendRows = computed(() => {
  const wide = Math.max(200, width.value)
  let rows = 1
  let x = 0
  for (const s of series.value) {
    const w = Math.min(wide, s.name.length * 6.6 + 76)
    if (x && x + w > wide) (rows++, (x = 0))
    x += w
  }
  return rows
})
const legendH = computed(() => (showLegend.value ? Math.min(legendRows.value * 20 + 6, props.height * 0.32) : 0))
const chartH = computed(() => Math.max(60, props.height - 26 - legendH.value))
const thr = computed(() => {
  const th = props.options.thresholds
  const v = [th?.crit, th?.warn].find((x) => x != null && x !== '')
  return v != null ? { value: Number(v), label: t('dashboards.w.threshold', { v: `${v}${props.data.format.suffix === '%' ? ' %' : ''}` }) } : null
})
const percentMax = computed(() => {
  if (props.options.max != null && props.options.max !== '') return Number(props.options.max)
  if (props.data.format.suffix !== '%') return null
  const peak = peakOf(series.value.map((s) => s.values))
  return style.value !== 'stacked' && peak <= 100 ? 100 : null
})

// ——— Bars: our own, stacked by series ———
const tickDecimals = (v) => (v === 0 ? 0 : v < 0.1 ? 3 : v < 1 ? 2 : v < 10 && !Number.isInteger(v) ? 1 : 0)
const bars = computed(() => {
  if (style.value !== 'bars') return null
  const n = props.data.times.length
  // No more than ~60 bars: neighboring points are combined into an average
  const per = Math.max(1, Math.ceil(n / 60))
  const groups = Math.ceil(n / per)
  const sums = Array.from({ length: groups }, (_, g) =>
    series.value.map((s) => {
      const xs = s.values.slice(g * per, g * per + per).filter((v) => v != null)
      return xs.length ? xs.reduce((a, b) => a + b, 0) / xs.length : 0
    }),
  )
  const max = niceCeil(Math.max(0, ...sums.map((g) => g.reduce((a, b) => a + b, 0))) * 1.1)
  const bw = width.value / groups
  const h = chartH.value
  return {
    max,
    labels: [0.5, 1].map((k) => ({ y: h - k * (h - 8), text: fmt(max * k, { decimals: tickDecimals(max * k) }) })),
    cols: sums.map((g, i) => {
      let y = h
      return {
        i,
        x: i * bw + bw * 0.15,
        w: Math.max(1, bw * 0.7),
        parts: g.map((v, k) => {
          const ph = (v / max) * (h - 8)
          y -= ph
          return { k, y, h: ph, color: series.value[k].color }
        }),
      }
    }),
    ticks: [0, 0.25, 0.5, 0.75, 1].map((k) => {
      const idx = Math.min(n - 1, Math.round(k * (n - 1)))
      return { x: k * width.value, text: axis.value[idx], edge: k === 0 ? 'start' : k === 1 ? 'end' : '' }
    }),
  }
})

const legend = computed(() =>
  series.value.map((s) => ({
    id: s.id,
    name: s.name,
    color: s.color,
    value: fmt(hover.value == null ? reduce(s.values) : s.values[hover.value], props.data.format),
  })),
)
</script>

<template>
  <div ref="box" class="wts">
    <template v-if="bars">
      <svg class="wts__bars" :width="width" :height="chartH" aria-hidden="true">
        <line v-for="l in bars.labels" :key="l.y" :x1="0" :x2="width" :y1="l.y" :y2="l.y" class="wts__grid" />
        <g v-for="c in bars.cols" :key="c.i">
          <rect v-for="p in c.parts" :key="p.k" :x="c.x" :y="p.y" :width="c.w" :height="Math.max(0, p.h)" :fill="p.color" rx="1.5" />
        </g>
      </svg>
      <span v-for="l in bars.labels" :key="`t${l.y}`" class="wts__ytick tnum" :style="{ top: `${l.y}px` }">{{ l.text }}</span>
      <div class="wts__x">
        <span v-for="tk in bars.ticks" :key="tk.x" :class="tk.edge && `is-${tk.edge}`" :style="{ left: `${tk.x}px` }">{{ tk.text }}</span>
      </div>
    </template>
    <TimeChart
      v-else
      :series="series.map((s) => ({ name: s.name, values: s.values }))"
      :labels="axis"
      :unit="data.format.suffix === '%' ? '%' : ''"
      :decimals="data.format.decimals"
      :colors="options.color ? series.map(() => options.color) : series.map((s) => s.color)"
      :stacked="style === 'stacked'"
      :fill="style === 'line' ? 'none' : style === 'area' ? 'all' : 'first'"
      :threshold="thr"
      :max="percentMax"
      :height="chartH"
    />

    <ul v-if="showLegend" class="wts__legend" :style="{ maxHeight: `${legendH}px` }">
      <li v-for="l in legend" :key="l.id">
        <i :style="{ background: options.color ?? l.color }" />
        <span class="wts__name" :title="l.name">{{ l.name }}</span>
        <b class="tnum">{{ l.value }}<small v-if="data.format.suffix && l.value !== '—'">{{ data.format.suffix === '%' ? '%' : ` ${data.format.suffix}` }}</small></b>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.wts {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  height: 100%;
  min-width: 0;
}

.wts__bars {
  display: block;
  overflow: visible;
}

.wts__grid {
  stroke: var(--line);
  stroke-dasharray: 2 4;
}

.wts__ytick {
  position: absolute;
  left: 2px;
  transform: translateY(-50%);
  padding: 0 4px;
  border-radius: 4px;
  font-size: 10.5px;
  color: var(--color-ash-gray);
  background: var(--w-bg, #fff);
}

.wts__x {
  position: relative;
  height: 20px;
  margin-top: 4px;
}

.wts__x span {
  position: absolute;
  transform: translateX(-50%);
  font-size: 11px;
  color: var(--color-ash-gray);
  white-space: nowrap;
}

.wts__x .is-start {
  transform: none;
}

.wts__x .is-end {
  transform: translateX(-100%);
}

.wts__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 14px;
  margin: 0;
  padding: 2px 0 0;
  overflow-y: auto;
  list-style: none;
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.wts__legend li {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  max-width: 100%;
  height: 18px;
}

.wts__legend i {
  flex: none;
  width: 9px;
  height: 3px;
  border-radius: 2px;
}

.wts__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.wts__legend b {
  font-weight: 500;
  color: var(--color-ink-black);
}
</style>
