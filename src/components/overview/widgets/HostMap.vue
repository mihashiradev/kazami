<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { hostStatus } from '@/lib/fleet'
import { metricValue } from '@/lib/format'
import { levelOf } from '@/lib/metrics'
import { metricInfo } from '@/lib/overview/catalog'
import { t } from '@/i18n'

// All hosts as tiles: the color is the metric level, the frame is an active alert
const props = defineProps({ options: { type: Object, required: true } })
const tm = useTelemetry()
const metric = computed(() => metricInfo(props.options.metric) ?? tm.METRICS[0])

const tiles = computed(() => {
  void tm.state.updatedAt
  return tm.HOSTS.filter((h) => !props.options.project || props.options.project === 'all' || h.project === props.options.project).map((h) => {
    const v = h.online ? tm.hostValue(h.id, metric.value.key) : null
    return { h, v, level: h.online ? levelOf(v, metric.value, h) : 'off', alert: hostStatus(h) === 'crit' }
  })
})
const counts = computed(() => ({
  warn: tiles.value.filter((x) => x.level === 'warn').length,
  crit: tiles.value.filter((x) => x.level === 'crit').length,
  off: tiles.value.filter((x) => x.level === 'off').length,
}))
</script>

<template>
  <UiCard class="hmap" :aria-label="t('overview.w.hostMap.aria', { metric: metric.label })">
    <UiCardHeader :title="t('overview.catalog.titles.hostMap', { metric: metric.label })">
      <span class="hmap__legend">
        <i class="is-ok" />{{ t('overview.w.hostMap.normal') }}
        <i class="is-warn" />{{ counts.warn }}
        <i class="is-crit" />{{ counts.crit }}
        <i class="is-off" />{{ counts.off }}
      </span>
    </UiCardHeader>
    <div class="hmap__grid">
      <RouterLink
        v-for="x in tiles"
        :key="x.h.id"
        :to="`/hosts/${x.h.id}`"
        class="cell"
        :class="[`is-${x.level}`, { 'has-alert': x.alert }]"
        :title="`${x.h.id}: ${x.h.online ? `${metricValue(x.v, metric)} ${metric.unit}` : t('overview.w.hostMap.offline')}${x.alert ? ` · ${t('overview.w.hostMap.hasAlert')}` : ''}`"
      >
        <span class="cell__name">{{ x.h.id }}</span>
        <span class="cell__val tnum">{{ x.h.online ? metricValue(x.v, metric) : '—' }}</span>
      </RouterLink>
    </div>
  </UiCard>
</template>

<style scoped>
.hmap {
  gap: 12px;
}

.hmap__legend {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.hmap__legend i {
  width: 8px;
  height: 8px;
  margin-left: 6px;
  border-radius: 2px;
}

.hmap__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(92px, 1fr));
  gap: 6px;
}

.cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  padding: 8px 10px;
  border-radius: 10px;
  transition: transform 0.15s, box-shadow 0.15s;
}

.cell:hover {
  transform: translateY(-1px);
  box-shadow: 0 2px 8px rgb(0 0 0 / 0.08);
}

.cell__name {
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  opacity: 0.8;
}

.cell__val {
  font-size: 15px;
  font-weight: 500;
}

.is-ok {
  color: var(--green-ink);
  background: var(--green-bg);
}

.is-warn {
  color: var(--orange-ink);
  background: var(--orange-bg);
}

.is-crit {
  color: #6e2116;
  background: #f6d5cf;
}

.is-off {
  color: var(--color-slate-gray);
  background: #e9e9ec;
}

.cell.has-alert {
  box-shadow: inset 0 0 0 1.5px var(--status-crit);
}

.hmap__legend i.is-ok {
  background: var(--status-ok);
}

.hmap__legend i.is-warn {
  background: var(--status-warn);
}

.hmap__legend i.is-crit {
  background: var(--status-crit);
}

.hmap__legend i.is-off {
  background: var(--color-smoke-gray);
}
</style>
