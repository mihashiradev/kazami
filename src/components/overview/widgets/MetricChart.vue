<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { hostById } from '@/lib/fleet'
import { metricValue } from '@/lib/format'
import { lastValue } from '@/lib/format'
import { metricInfo } from '@/lib/overview/catalog'
import { t } from '@/i18n'

// One reading of several hosts on a common chart, without averaging
const props = defineProps({ options: { type: Object, required: true } })
const tm = useTelemetry()

const metric = computed(() => metricInfo(props.options.metric) ?? tm.METRICS[0])
const hosts = computed(() => (props.options.hosts ?? []).map(hostById).filter(Boolean))
const series = computed(() => hosts.value.map((h) => ({ name: h.id, values: tm.state.series[h.id]?.[metric.value.key] ?? [] })))
const threshold = computed(() => (metric.value.limits && typeof metric.value.limits === 'object' ? { value: metric.value.limits.warn, label: t('overview.w.metricChart.threshold') } : null))
</script>

<template>
  <UiCard class="mchart" :aria-label="t('overview.catalog.titles.metricChart', { metric: metric.label })">
    <UiCardHeader :title="t('overview.catalog.titles.metricChart', { metric: metric.label })">
      <span class="mchart__unit">{{ metric.unit }}</span>
    </UiCardHeader>
    <template v-if="series.length">
      <ul class="mchart__legend">
        <li v-for="(s, i) in series" :key="s.name" :style="{ '--c': `var(--series-${(i % 5) + 1})` }">
          <RouterLink :to="`/hosts/${s.name}`">{{ s.name }}</RouterLink>
          <b class="tnum">{{ metricValue(lastValue(s.values), metric) }}</b>
        </li>
      </ul>
      <TimeChart :series="series" :labels="tm.labels.value" :unit="metric.unit" :decimals="metric.decimals" :max="metric.max ?? null" :threshold="threshold" :height="170" fill="none" />
    </template>
    <p v-else class="mchart__empty">{{ t('overview.w.metricChart.empty') }}</p>
  </UiCard>
</template>

<style scoped>
.mchart {
  gap: 10px;
}

.mchart__unit {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.mchart__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  font-size: 12.5px;
}

.mchart__legend li {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.mchart__legend li::before {
  content: '';
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--c);
}

.mchart__legend a {
  color: var(--color-slate-gray);
}

.mchart__legend a:hover {
  color: var(--color-ink-black);
}

.mchart__legend b {
  font-weight: 500;
}

.mchart__empty {
  margin: auto 0;
  font-size: 13.5px;
  color: var(--color-slate-gray);
}
</style>
