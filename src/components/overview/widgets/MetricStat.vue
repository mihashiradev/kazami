<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiDelta from '@/components/ui/UiDelta.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import AreaChart from '@/components/charts/AreaChart.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { hostById } from '@/lib/fleet'
import { lastValue, mean, metricValue, withUnit } from '@/lib/format'
import { levelOf, limitsFor } from '@/lib/metrics'
import { metricInfo } from '@/lib/overview/catalog'
import { t } from '@/i18n'

// One number in large type: the current value of a host reading, the change and a sparkline
const props = defineProps({ options: { type: Object, required: true } })
const tm = useTelemetry()

const host = computed(() => hostById(props.options.host))
const metric = computed(() => metricInfo(props.options.metric) ?? tm.METRICS[0])
const values = computed(() => tm.state.series[host.value?.id]?.[metric.value.key] ?? [])
const current = computed(() => lastValue(values.value))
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
        <RouterLink :to="`/hosts/${host?.id}`" class="mstat__title">{{ metric.label }} · {{ host?.id ?? t('overview.w.metricStat.hostRemoved') }}</RouterLink>
      </template>
      <UiStatusDot :status="!host?.online ? 'off' : level" />
    </UiCardHeader>
    <template v-if="host?.online">
      <p class="mstat__value tnum" :class="`is-${level}`">
        {{ metricValue(current, metric) }}<small>{{ metric.unit }}</small>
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
    <p v-else class="mstat__off">{{ host ? t('overview.w.metricStat.offlineFor', { min: host.silentMin }) : t('overview.w.metricStat.offline') }}</p>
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
  color: #a8691a;
}

.mstat__value.is-crit {
  color: #a63a29;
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
