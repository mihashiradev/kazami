<script setup>
import { computed } from 'vue'
import { fmt, levelOf, reduce } from '@/lib/dashboards/widgets'

// Status grid: one tile per series, background by thresholds. Neutral without thresholds.
const props = defineProps({
  data: { type: Object, required: true },
  options: { type: Object, default: () => ({}) },
})

const tiles = computed(() =>
  props.data.series.map((s) => {
    const v = reduce(s.values, props.options.reducer)
    return { id: s.id, name: s.name, value: fmt(v, props.data.format), level: v == null ? 'off' : levelOf(v, props.options.thresholds) }
  }),
)
</script>

<template>
  <div class="wgrid">
    <div v-for="t in tiles" :key="t.id" class="wgrid__tile" :class="`is-${t.level}`" :title="`${t.name}: ${t.value}`">
      <span class="wgrid__name">{{ t.name }}</span>
      <span class="wgrid__value tnum">{{ t.value }}<small v-if="data.format.suffix && t.value !== '—'"> {{ data.format.suffix }}</small></span>
    </div>
  </div>
</template>

<style scoped>
.wgrid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(104px, 1fr));
  grid-auto-rows: minmax(52px, auto);
  gap: 6px;
  height: 100%;
  overflow-y: auto;
  align-content: start;
}

.wgrid__tile {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 2px;
  min-width: 0;
  padding: 6px 10px;
  border-radius: 10px;
  background: rgb(63 154 98 / 0.12);
  color: var(--green-ink);
}

.wgrid__tile.is-warn {
  background: rgb(212 137 42 / 0.18);
  color: var(--warn-deep);
}

.wgrid__tile.is-crit {
  background: rgb(204 74 54 / 0.16);
  color: var(--crit-deep);
}

.wgrid__tile.is-off {
  background: repeating-linear-gradient(135deg, var(--line) 0 4px, var(--surface-stripe) 4px 8px);
  color: var(--color-slate-gray);
}

.wgrid__name {
  font-size: 11.5px;
  opacity: 0.85;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.wgrid__value {
  font-size: 15px;
  font-weight: 600;
}

.wgrid__value small {
  font-size: 11px;
  font-weight: 400;
}
</style>
