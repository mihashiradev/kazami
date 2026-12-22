<script setup>
import { computed } from 'vue'
import { LEVEL_COLOR, fmt, hasThresholds, levelOf, reduce } from '@/lib/dashboards/widgets'

// Bars: series in descending order, length is the share of the maximum (or of the given max).
const props = defineProps({
  data: { type: Object, required: true },
  options: { type: Object, default: () => ({}) },
})

const rows = computed(() => {
  const o = props.options
  const list = props.data.series
    .map((s) => ({ s, v: reduce(s.values, o.reducer) }))
    .filter((r) => r.v != null)
    .sort((a, b) => (o.sort === 'asc' ? a.v - b.v : b.v - a.v))
    .slice(0, Number(o.limit) || 10)
  const peak = Math.max(...list.map((r) => r.v), 0)
  const max = o.max != null && o.max !== '' ? Number(o.max) : props.data.format.suffix === '%' && peak <= 100 ? 100 : peak || 1
  const hasThr = hasThresholds(o.thresholds)
  return list.map(({ s, v }) => ({
    id: s.id,
    name: s.name,
    value: fmt(v, props.data.format),
    pct: Math.min(100, Math.max(0, (v / max) * 100)),
    color: hasThr ? LEVEL_COLOR[levelOf(v, o.thresholds)] : o.color ?? s.color,
  }))
})
</script>

<template>
  <ul class="wbar">
    <li v-for="r in rows" :key="r.id">
      <span class="wbar__name" :title="r.name">{{ r.name }}</span>
      <span class="wbar__track"><span :style="{ width: `${r.pct}%`, background: r.color }" /></span>
      <span class="wbar__value tnum">{{ r.value }}<small v-if="data.format.suffix"> {{ data.format.suffix }}</small></span>
    </li>
  </ul>
</template>

<style scoped>
.wbar {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 8px;
  height: 100%;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}

.wbar li {
  display: grid;
  grid-template-columns: minmax(70px, 34%) minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  font-size: 12.5px;
}

.wbar__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-ink-soft);
}

.wbar__track {
  height: 10px;
  overflow: hidden;
  border-radius: 9999px;
  background: var(--line-soft);
}

.wbar__track span {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition: width 0.5s var(--ease-out);
}

.wbar__value {
  min-width: 64px;
  font-weight: 500;
  text-align: right;
  white-space: nowrap;
}

.wbar__value small {
  font-weight: 400;
  color: var(--color-slate-gray);
}
</style>
