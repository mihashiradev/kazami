<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiDelta from '@/components/ui/UiDelta.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import AreaChart from '@/components/charts/AreaChart.vue'
import { useHostSeries } from '@backend/overview'
import { metricOf, useFleetState } from '@/composables/useFleetState'
import { lastValue, mean, metricValue, withUnit } from '@/lib/format'
import { levelOf, limitsFor, metricInfo } from '@/lib/metrics'
import { t } from '@/i18n'

// One number in large type: the current value of a host reading, the change and a sparkline
const props = defineProps({ options: { type: Object, required: true } })
const { hostById } = useFleetState()

const row = computed(() => hostById(props.options.host))
const host = computed(() => row.value?.host)
const metric = computed(() => metricInfo(props.options.metric))
const { data } = useHostSeries(() => row.value && { metric: metric.value.key, hosts: [row.value.id] })
const values = computed(() => (data.value.metric === metric.value.key && data.value.byHost[host.value?.id]) || [])
const current = computed(() => (data.value.past ? lastValue(values.value) : row.value ? metricOf(row.value, metric.value.key) : null))
const delta = computed(() => {
  const prev = mean(values.value.slice(0, -1))
  return current.value == null || !prev ? null : ((current.value - prev) / prev) * 100
})
const level = computed(() => levelOf(current.value, metric.value, host.value))
const limits = computed(() => limitsFor(metric.value, host.value))
const domain = computed(() => (metric.value.max ? [0, metric.value.max] : null))
</script>

<template>
  <UiCard class="mstat" :aria-label="`${metric.label} ${host?.id}`">
    <UiCardHeader>
      <template #title>
        <RouterLink v-if="host" :to="`/hosts/${host.id}`" class="mstat__title">{{ metric.label }} · {{ host.id }}</RouterLink>
        <span v-else>{{ metric.label }} · {{ t('overview.w.metricStat.hostRemoved') }}</span>
      </template>
      <UiStatusDot :status="!host?.online ? 'off' : level" />
    </UiCardHeader>
    <template v-if="host?.online">
      <p class="mstat__value tnum" :class="`is-${level}`">
        {{ current == null ? '—' : metricValue(current, metric) }}<small>{{ metric.unit }}</small>
      </p>
      <UiDelta :value="delta" :note="t('overview.w.metricStat.vsAvg')" />
      <AreaChart
        class="mstat__chart"
        :values="values"
        :height="56"
        :grid="false"
        :domain="domain"
        :threshold="limits ? { value: limits.warn } : null"
        :format="(v) => withUnit(v, metric)"
        fill
      />
    </template>
    <p v-else class="mstat__off">{{ host ? t('overview.w.metricStat.offlineFor', { min: host.silentMin }) : options.host ? t('overview.w.host.gone', { host: options.host }) : t('overview.w.metricStat.pick') }}</p>
  </UiCard>
</template>

<style scoped>
.mstat {
  gap: 4px;
}

.mstat__title:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.mstat__value {
  font-size: 34px;
  font-weight: 500;
  letter-spacing: -0.8px;
  line-height: 1.1;
}

.mstat__value small {
  margin-left: 3px;
  font-size: 15px;
  font-weight: 400;
  letter-spacing: 0;
  color: var(--color-slate-gray);
}

.mstat__value.is-warn {
  color: var(--warn-mid);
}

.mstat__value.is-crit {
  color: var(--crit-text);
}

.mstat__chart {
  margin-top: auto;
  padding-top: 10px;
}

.mstat__off {
  margin: auto 0;
  font-size: 13.5px;
  color: var(--color-slate-gray);
}
</style>
