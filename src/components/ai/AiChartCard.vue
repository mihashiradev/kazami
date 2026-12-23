<script setup>
import { computed, ref } from 'vue'
import { ArrowRight, Check, LayoutDashboard } from 'lucide-vue-next'
import WidgetPin from '@/components/dashboards/WidgetPin.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import { provideCrosshair } from '@/composables/useCrosshair'
import { lastValue, num } from '@/lib/format'
import { uid } from '@/lib/dashboards/look'
import { UNITS, freshWidget } from '@/lib/dashboards/widgets'
import { t } from '@/i18n'

// A chart inside an answer: title, legend with values at the cursor point,
// "add to dashboard" and a link to the data source.
const props = defineProps({ chart: { type: Object, required: true } })

const hover = provideCrosshair()
const pinned = ref('') // id of the dashboard it was added to
const widget = computed(() => {
  const w = freshWidget('timeseries', uid())
  w.title = props.chart.title
  w.data = { mode: 'promql', queries: [{ expr: props.chart.query, legend: props.chart.legend ?? '' }] }
  if (UNITS.some((u) => u.value === props.chart.widgetUnit)) w.options.unit = props.chart.widgetUnit
  return w
})

const when = computed(() => (hover.value == null ? props.chart.subtitle : (props.chart.moments ?? props.chart.labels)[hover.value] ?? ''))
const suffix = computed(() => (props.chart.unit ? ` ${props.chart.unit}` : ''))
const legend = computed(() =>
  props.chart.series.map((s, k) => ({
    name: s.name,
    color: `var(--series-${(k % 5) + 1})`,
    value: num(hover.value == null ? lastValue(s.values) : s.values[hover.value], props.chart.decimals ?? 1),
  })),
)
</script>

<template>
  <article class="ai-chart">
    <header class="ai-chart__head">
      <div class="ai-chart__titles">
        <h4>{{ chart.title }}</h4>
        <p class="tnum" :class="{ 'is-hover': hover != null }">{{ when }}</p>
      </div>
      <RouterLink v-if="pinned" :to="`/dashboards/${pinned}`" class="ai-chart__icon is-done" :title="t('ai.chart.pinned')" :aria-label="t('ai.chart.pinned')">
        <Check :size="15" />
      </RouterLink>
      <UiPopover v-else-if="chart.query" align="end" :width="260" class="ai-chart__pin">
        <template #trigger="{ toggle, open }">
          <button type="button" class="ai-chart__icon" :title="t('ai.chart.pin')" :aria-label="t('ai.chart.pin')" :aria-expanded="open" aria-haspopup="dialog" @click="toggle">
            <LayoutDashboard :size="15" />
          </button>
        </template>
        <WidgetPin :widget="widget" @done="pinned = $event" />
      </UiPopover>
      <RouterLink v-if="chart.to" :to="chart.to" class="ai-chart__icon is-round" :title="t('ai.chart.open')" :aria-label="t('ai.chart.openSource')">
        <ArrowRight :size="14" />
      </RouterLink>
    </header>

    <ul class="ai-chart__legend">
      <li v-for="l in legend" :key="l.name">
        <i :style="{ background: l.color }" aria-hidden="true" />{{ l.name }}
        <b class="tnum">{{ l.value }}{{ suffix }}</b>
      </li>
    </ul>

    <TimeChart
      :series="chart.series"
      :labels="chart.labels"
      :unit="chart.unit"
      :decimals="chart.decimals ?? 1"
      :threshold="chart.threshold"
      :max="chart.max"
      :height="140"
    />
  </article>
</template>

<style scoped>
.ai-chart {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  padding: 14px 16px 8px;
  border: 1px solid var(--border-hairline);
  border-radius: var(--radius-card);
  background: var(--color-paper-white);
  --surface-card-mist: var(--color-paper-white);
}

.ai-chart__head {
  display: flex;
  align-items: flex-start;
  gap: 4px;
}

.ai-chart__titles {
  flex: 1;
  min-width: 0;
}

.ai-chart__pin {
  flex: none;
}

.ai-chart__titles h4 {
  margin: 0;
  font-size: 13.5px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ai-chart__titles p {
  margin-top: 2px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.ai-chart__titles p.is-hover {
  color: var(--color-ink-black);
}

.ai-chart__icon {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  flex: none;
  border-radius: 7px;
  color: var(--color-slate-gray);
  transition: background 0.15s, color 0.15s;
}

.ai-chart__icon:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.ai-chart__icon.is-done {
  color: var(--status-ok);
}

.ai-chart__icon.is-round svg {
  padding: 2px;
  border: 1.4px solid currentColor;
  border-radius: 50%;
  box-sizing: content-box;
}

.ai-chart__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.ai-chart__legend li {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.ai-chart__legend i {
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.ai-chart__legend b {
  font-weight: 500;
  color: var(--color-ink-black);
}
</style>
