<script setup>
import { computed } from 'vue'
import { LEVEL_COLOR, fmt, hasThresholds, levelOf, reduce } from '@/lib/dashboards/widgets'

// Number: one value in large type, color by thresholds, the trend below it.
// With several series, a grid, up to six.
const props = defineProps({
  data: { type: Object, required: true },
  options: { type: Object, default: () => ({}) },
  height: { type: Number, default: 120 },
})

const items = computed(() =>
  props.data.series.slice(0, 6).map((s) => {
    const value = reduce(s.values, props.options.reducer)
    const level = levelOf(value, props.options.thresholds)
    const hasThr = hasThresholds(props.options.thresholds)
    const xs = s.values.map((v) => v ?? null)
    const vals = xs.filter((v) => v != null)
    const lo = Math.min(...vals)
    const hi = Math.max(...vals)
    const span = hi - lo || 1
    const pts = xs.map((v, i) => (v == null ? null : [(i / (xs.length - 1)) * 100, 28 - ((v - lo) / span) * 24]))
    const d = pts.filter(Boolean).map((p, i) => `${i ? 'L' : 'M'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ')
    const first = pts.find(Boolean)
    const last = pts.findLast(Boolean)
    return {
      id: s.id,
      name: s.name,
      value: fmt(value, props.data.format),
      level,
      color: hasThr ? LEVEL_COLOR[level] : props.options.color ?? 'var(--color-ink-black)',
      line: hi > lo ? d : '',
      area: d && first ? `${d} L${last[0]},30 L${first[0]},30 Z` : '',
    }
  }),
)
const multi = computed(() => items.value.length > 1)
</script>

<template>
  <div class="wstat" :class="{ 'is-multi': multi, 'has-spark': options.sparkline && items.some((x) => x.line) }">
    <div v-for="it in items" :key="it.id" class="wstat__item" :style="{ '--c': it.color }">
      <span v-if="multi" class="wstat__name" :title="it.name">{{ it.name }}</span>
      <span class="wstat__value tnum">
        {{ it.value }}<small v-if="data.format.suffix && it.value !== '—'">{{ data.format.suffix }}</small>
      </span>
      <svg v-if="options.sparkline && it.line" class="wstat__spark" viewBox="0 0 100 30" preserveAspectRatio="none" aria-hidden="true">
        <path :d="it.area" class="wstat__area" />
        <path :d="it.line" class="wstat__line" vector-effect="non-scaling-stroke" />
      </svg>
    </div>
  </div>
</template>

<style scoped>
.wstat {
  container-type: size;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
  gap: 10px;
  height: 100%;
}

.wstat__item {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: center;
  min-width: 0;
  overflow: hidden;
}

/* The trend goes below the number, not behind it */
.has-spark:not(.is-multi) .wstat__item {
  justify-content: flex-start;
}

.has-spark:not(.is-multi) .wstat__spark {
  height: calc(100% - clamp(22px, 34cqh, 56px) * 1.05 - 10px);
}

.wstat__name {
  font-size: 11.5px;
  color: var(--color-slate-gray);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.wstat__value {
  position: relative;
  z-index: 1;
  font-size: clamp(22px, 34cqh, 56px);
  font-weight: 500;
  line-height: 1.05;
  letter-spacing: -0.02em;
  color: var(--c);
  white-space: nowrap;
}

.is-multi .wstat__value {
  font-size: clamp(18px, 22cqh, 34px);
}

.wstat__value small {
  margin-left: 4px;
  font-size: 0.45em;
  font-weight: 400;
  color: var(--color-slate-gray);
}

.wstat__spark {
  position: absolute;
  inset: auto 0 0;
  width: 100%;
  height: 45%;
}

.wstat__area {
  fill: var(--c);
  opacity: 0.08;
}

.wstat__line {
  fill: none;
  stroke: var(--c);
  stroke-width: 1.5;
  opacity: 0.6;
}
</style>
