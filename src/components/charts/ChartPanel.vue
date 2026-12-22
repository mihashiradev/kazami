<script setup>
import { computed } from 'vue'
import TimeChart from './TimeChart.vue'
import { useCrosshair } from '@/composables/useCrosshair'
import { mean, num } from '@/lib/format'
import { t } from '@/i18n'

// Chart card: title, chart and a table legend (as in Grafana):
// the value at the cursor point (or the current one), the average and maximum for the period.
const props = defineProps({
  chart: { type: Object, required: true },
  labels: { type: Array, default: () => [] },
  tipLabels: { type: Array, default: null },
  height: { type: Number, default: 170 },
})

const hover = useCrosshair()
const d = computed(() => props.chart.decimals ?? 1)
const fmt = (v) => (v == null ? '—' : num(v, d.value))

const when = computed(() => {
  const i = hover.value
  if (i == null) return t('charts.now')
  return (props.tipLabels ?? props.labels)[i] ?? ''
})

const legend = computed(() =>
  props.chart.series.map((s, k) => {
    const vals = s.values.filter((v) => v != null)
    // "Now" is exactly the last point: if there is no data, we honestly show a dash
    const at = hover.value == null ? s.values.at(-1) : s.values[hover.value]
    return {
      name: s.name,
      color: `var(--series-${(k % 5) + 1})`,
      now: fmt(at),
      avg: fmt(mean(s.values)),
      max: fmt(vals.length ? Math.max(...vals) : null),
    }
  }),
)
</script>

<template>
  <section class="chart-panel" :aria-label="chart.title">
    <header class="chart-panel__head">
      <h3>{{ chart.title }}</h3>
      <span v-if="chart.unit" class="chart-panel__unit">{{ chart.unit }}</span>
      <span class="chart-panel__when tnum" :class="{ 'is-hover': hover != null }">{{ when }}</span>
    </header>

    <TimeChart
      :series="chart.series"
      :labels="labels"
      :unit="chart.unit"
      :decimals="d"
      :stacked="chart.stacked"
      :max="chart.max"
      :threshold="chart.threshold"
      :height="height"
    />

    <table class="chart-panel__legend">
      <thead>
        <tr>
          <th />
          <th>{{ hover == null ? t('charts.now') : t('charts.atPoint') }}</th>
          <th class="is-extra">{{ t('charts.avg') }}</th>
          <th class="is-extra">{{ t('charts.max') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="l in legend" :key="l.name">
          <td>
            <span class="chart-panel__name">
              <span class="chart-panel__swatch" :style="{ background: l.color }" />
              {{ l.name }}
            </span>
          </td>
          <td class="tnum is-now">{{ l.now }}</td>
          <td class="tnum is-extra">{{ l.avg }}</td>
          <td class="tnum is-extra">{{ l.max }}</td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.chart-panel {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  padding: 16px 18px 12px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.chart-panel__head {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
}

.chart-panel__head h3 {
  min-width: 0;
  font-size: 14px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.chart-panel__unit {
  font-size: 12px;
  color: var(--color-ash-gray);
  white-space: nowrap;
}

.chart-panel__when {
  margin-left: auto;
  font-size: 12px;
  color: var(--color-ash-gray);
  white-space: nowrap;
}

.chart-panel__when.is-hover {
  color: var(--color-ink-black);
}

.chart-panel__legend {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

.chart-panel__legend th {
  padding-bottom: 4px;
  font-size: 11px;
  font-weight: 400;
  text-align: right;
  color: var(--color-ash-gray);
}

.chart-panel__legend td {
  height: 24px;
  border-top: 1px solid var(--line);
  text-align: right;
  color: var(--color-slate-gray);
  white-space: nowrap;
}

.chart-panel__legend td:first-child {
  text-align: left;
  color: var(--color-ink-black);
}

.chart-panel__name {
  display: flex;
  align-items: center;
  gap: 7px;
}

.chart-panel__legend th:not(:first-child),
.chart-panel__legend td:not(:first-child) {
  width: 64px;
}

.chart-panel__legend td.is-now {
  font-weight: 500;
  color: var(--color-ink-black);
}

.chart-panel__swatch {
  width: 10px;
  height: 3px;
  border-radius: 2px;
  flex: none;
}

@container (max-width: 340px) {
  .chart-panel__legend .is-extra {
    display: none;
  }
}
</style>
