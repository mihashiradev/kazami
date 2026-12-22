<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import { useHostSeries } from '@backend/overview'
import { useFleetState } from '@/composables/useFleetState'
import { lastValue, metricValue } from '@/lib/format'
import { metricInfo } from '@/lib/metrics'
import { axisLabels } from '@/lib/time'
import { t } from '@/i18n'

// One reading of several hosts on a common chart, without averaging
const props = defineProps({ options: { type: Object, required: true } })
const { hostById } = useFleetState()

const metric = computed(() => metricInfo(props.options.metric))
const hosts = computed(() => (props.options.hosts ?? []).filter(hostById))
const { data } = useHostSeries(() => ({ metric: metric.value.key, hosts: hosts.value }))
const blank = computed(() => data.value.times.map(() => null))
const series = computed(() => (data.value.metric === metric.value.key ? hosts.value.map((name) => ({ name, values: data.value.byHost[name] ?? blank.value })) : []))
const labels = computed(() => axisLabels(data.value.times))
const last = (values) => (lastValue(values) == null ? '—' : metricValue(lastValue(values), metric.value))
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
          <b class="tnum">{{ last(s.values) }}</b>
        </li>
      </ul>
      <TimeChart :series="series" :labels="labels" :unit="metric.unit" :decimals="metric.decimals" :max="metric.max ?? null" :threshold="threshold" :height="170" fill="none" />
    </template>
    <p v-else-if="!hosts.length" class="mchart__empty">{{ t('overview.w.metricChart.empty') }}</p>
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
