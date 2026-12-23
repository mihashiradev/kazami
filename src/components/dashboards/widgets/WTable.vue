<script setup>
import { computed, ref } from 'vue'
import { ArrowDown, ArrowUp } from 'lucide-vue-next'
import { LEVEL_COLOR, fmt, hasThresholds, levelOf, reduce } from '@/lib/dashboards/widgets'
import { t } from '@/i18n'

// Table of series: name, sparkline and value; a click on a header sorts.
const props = defineProps({
  data: { type: Object, required: true },
  options: { type: Object, default: () => ({}) },
})

const desc = ref(true)
const trend = computed(() => props.options.sparkline && props.data.times.length > 1) // counting as a whole gives one number
const rows = computed(() => {
  const o = props.options
  const hasThr = hasThresholds(o.thresholds)
  return props.data.series
    .map((s) => {
      const v = reduce(s.values, o.reducer)
      const xs = s.values.filter((x) => x != null)
      const lo = Math.min(...xs)
      const span = Math.max(...xs) - lo || 1
      const line = s.values
        .map((x, i) => (x == null ? null : `${(i / (s.values.length - 1)) * 100},${18 - ((x - lo) / span) * 16}`))
        .filter(Boolean)
        .map((p, i) => `${i ? 'L' : 'M'}${p}`)
        .join(' ')
      return { id: s.id, name: s.name, v, value: fmt(v, props.data.format), line, color: hasThr ? LEVEL_COLOR[levelOf(v, o.thresholds)] : 'var(--color-ink-black)', spark: s.color }
    })
    .sort((a, b) => (desc.value ? 1 : -1) * ((b.v ?? -Infinity) - (a.v ?? -Infinity)))
    .slice(0, Number(o.limit) || 50)
})
</script>

<template>
  <div class="wtable">
    <table>
      <thead>
        <tr>
          <th>{{ t('metrics.result.series') }}</th>
          <th v-if="trend" class="is-spark">{{ t('dashboards.w.trend') }}</th>
          <th class="is-num">
            <button type="button" @click="desc = !desc">
              {{ t('dashboards.w.value') }}
              <ArrowDown v-if="desc" :size="11" />
              <ArrowUp v-else :size="11" />
            </button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="r in rows" :key="r.id">
          <td class="wtable__name" :title="r.name">{{ r.name }}</td>
          <td v-if="trend" class="is-spark">
            <svg viewBox="0 0 100 20" preserveAspectRatio="none" aria-hidden="true">
              <path :d="r.line" :stroke="r.spark" vector-effect="non-scaling-stroke" />
            </svg>
          </td>
          <td class="is-num tnum" :style="{ color: r.color }">
            {{ r.value }}<small v-if="data.format.suffix"> {{ data.format.suffix }}</small>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.wtable {
  height: 100%;
  overflow: auto;
}

table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12.5px;
}

th {
  position: sticky;
  top: 0;
  z-index: 1;
  padding: 0 0 6px;
  font-size: 11.5px;
  font-weight: 400;
  text-align: left;
  color: var(--color-ash-gray);
  background: var(--w-bg, #fff);
}

th button {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: inherit;
}

td {
  height: 30px;
  border-top: 1px solid var(--line-soft);
}

.wtable__name {
  max-width: 0;
  width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.is-spark {
  width: 90px;
  padding: 0 10px;
}

.is-spark svg {
  display: block;
  width: 90px;
  height: 18px;
}

.is-spark path {
  fill: none;
  stroke-width: 1.4;
}

.is-num {
  text-align: right;
  white-space: nowrap;
  font-weight: 500;
}

.is-num small {
  font-weight: 400;
  color: var(--color-slate-gray);
}
</style>
