<script setup>
import { computed } from 'vue'
import { niceCeil } from '@/lib/chart'
import { LEVEL_COLOR, fmt, hasThresholds, levelOf, reduce } from '@/lib/dashboards/widgets'

// Gauge: a 240° arc, filled up to the value, threshold zones along the edge.
const props = defineProps({
  data: { type: Object, required: true },
  options: { type: Object, default: () => ({}) },
  height: { type: Number, default: 160 },
})

const R = 40
const SWEEP = 240
const START = 150 // clockwise from "eight o'clock"
const polar = (deg, r = R) => {
  const a = (deg * Math.PI) / 180
  return [50 + r * Math.cos(a), 50 + r * Math.sin(a)]
}
const arc = (from, to, r = R) => {
  const [x1, y1] = polar(START + from * SWEEP, r)
  const [x2, y2] = polar(START + to * SWEEP, r)
  return `M${x1.toFixed(2)},${y1.toFixed(2)} A${r},${r} 0 ${(to - from) * SWEEP > 180 ? 1 : 0} 1 ${x2.toFixed(2)},${y2.toFixed(2)}`
}

const items = computed(() => {
  const o = props.options
  const all = props.data.series.slice(0, 4)
  const peak = Math.max(0, ...all.flatMap((s) => s.values.filter((v) => v != null)))
  const min = o.min != null && o.min !== '' ? Number(o.min) : 0
  const max = o.max != null && o.max !== '' ? Number(o.max) : props.data.format.suffix === '%' && peak <= 100 ? 100 : niceCeil(peak * 1.2 || 1)
  const pos = (v) => Math.min(1, Math.max(0, (v - min) / (max - min || 1)))
  const th = o.thresholds
  const zones = []
  if (hasThresholds(th)) {
    const above = th.mode !== 'below'
    const w = th.warn != null && th.warn !== '' ? pos(Number(th.warn)) : null
    const c = th.crit != null && th.crit !== '' ? pos(Number(th.crit)) : null
    if (above) {
      if (w != null) zones.push({ from: w, to: c ?? 1, color: LEVEL_COLOR.warn })
      if (c != null) zones.push({ from: c, to: 1, color: LEVEL_COLOR.crit })
    } else {
      if (w != null) zones.push({ from: c ?? 0, to: w, color: LEVEL_COLOR.warn })
      if (c != null) zones.push({ from: 0, to: c, color: LEVEL_COLOR.crit })
    }
  }
  return all.map((s) => {
    const value = reduce(s.values, o.reducer)
    const level = levelOf(value, th)
    return {
      id: s.id,
      name: s.name,
      value: fmt(value, props.data.format),
      fill: value == null ? 0 : pos(value),
      color: zones.length ? LEVEL_COLOR[level] : o.color ?? 'var(--series-1)',
      zones,
      min: fmt(min, { decimals: 0 }),
      max: fmt(max, { decimals: 0 }),
    }
  })
})
</script>

<template>
  <div class="wgauge">
    <figure v-for="it in items" :key="it.id" class="wgauge__item">
      <svg viewBox="0 0 100 86" aria-hidden="true">
        <path :d="arc(0, 1)" class="wgauge__track" />
        <path v-for="(z, k) in it.zones" :key="k" :d="arc(z.from, z.to, R + 7)" class="wgauge__zone" :style="{ stroke: z.color }" />
        <path v-if="it.fill > 0.002" :d="arc(0, it.fill)" class="wgauge__fill" :style="{ stroke: it.color }" />
        <text x="50" y="52" class="wgauge__value tnum" :style="{ fill: it.color }">{{ it.value }}</text>
        <text x="50" y="63" class="wgauge__unit">{{ data.format.suffix }}</text>
        <text x="20" y="84" class="wgauge__edge">{{ it.min }}</text>
        <text x="80" y="84" class="wgauge__edge">{{ it.max }}</text>
      </svg>
      <figcaption v-if="items.length > 1" :title="it.name">{{ it.name }}</figcaption>
    </figure>
  </div>
</template>

<style scoped>
.wgauge {
  display: flex;
  align-items: center;
  justify-content: space-around;
  gap: 8px;
  height: 100%;
  min-height: 0;
}

.wgauge__item {
  display: flex;
  flex-direction: column;
  align-items: center;
  flex: 1;
  min-width: 0;
  height: 100%;
  margin: 0;
}

.wgauge__item svg {
  width: 100%;
  height: 100%;
  min-height: 0;
  max-height: 100%;
}

.wgauge__track,
.wgauge__fill {
  fill: none;
  stroke-width: 9;
  stroke-linecap: round;
}

.wgauge__track {
  stroke: var(--line);
}

.wgauge__fill {
  transition: stroke 0.3s;
}

.wgauge__zone {
  fill: none;
  stroke-width: 2.5;
  opacity: 0.85;
}

.wgauge__value {
  font-size: 15px;
  font-weight: 600;
  text-anchor: middle;
}

.wgauge__unit {
  font-size: 7px;
  text-anchor: middle;
  fill: var(--color-slate-gray);
}

.wgauge__edge {
  font-size: 6.5px;
  text-anchor: middle;
  fill: var(--color-ash-gray);
}

figcaption {
  max-width: 100%;
  font-size: 11.5px;
  color: var(--color-slate-gray);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
