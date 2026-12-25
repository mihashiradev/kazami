<script setup>
import { computed } from 'vue'
import TrendFill from '@/components/charts/TrendFill.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useHostSeries } from '@backend/overview'
import { level } from '@/lib/hostRows'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// Host load as a list: name, trend over the period and current value.
// For a project of several machines it is clearer than a map of squares; the most loaded on top.
// Rows share the whole card height: the fewer the hosts, the larger their charts.
const props = defineProps({
  hosts: { type: Array, required: true }, // host rows
  metric: { type: String, required: true }, // cpu | mem | disk | load
  limit: { type: Number, default: 8 },
})

// Load is compared per core, otherwise a 16-core server is always "more loaded" than a Raspberry Pi
const ratio = (r) => {
  const v = r[props.metric]
  if (v == null) return -1
  return props.metric === 'load' ? v / r.host.cores : v / 100
}

const top = computed(() => [...props.hosts].sort((a, b) => ratio(b) - ratio(a)).slice(0, props.limit))
const { data } = useHostSeries(() => ({ metric: props.metric, hosts: top.value.map((r) => r.id).sort(), coarse: true }))
const rows = computed(() =>
  top.value.map((r) => {
    const series = data.value.metric === props.metric ? (data.value.byHost[r.id] ?? []) : []
    return {
      ...r,
      series,
      domain: props.metric === 'load' ? [0, Math.max(r.host.cores, ...series.filter((v) => v != null))] : [0, 100],
      value: r[props.metric],
      tone: r.host.online ? level(props.metric, r[props.metric], r.host) : '',
    }
  }),
)
const text = (r) => {
  if (!r.host.online) return t('projects.hostLoad.offline')
  if (r.value == null) return '—'
  return props.metric === 'load' ? num(r.value, 2) : `${num(r.value, 0)} %`
}
const rest = computed(() => props.hosts.length - rows.value.length)
</script>

<template>
  <ul class="hload" :style="{ '--hload-n': rows.length }">
    <li v-for="r in rows" :key="r.id">
      <RouterLink :to="`/hosts/${r.id}`" class="hload__row" :class="[r.tone, { 'is-off': !r.host.online }]">
        <UiStatusDot :status="!r.host.online ? 'crit' : r.problem ? 'warn' : 'ok'" />
        <span class="hload__name">
          <b>{{ r.id }}</b>
          <small v-if="metric === 'load'">{{ t('projects.hostLoad.cores', r.host.cores) }}</small>
        </span>
        <TrendFill v-if="r.host.online" :values="r.series" :domain="r.domain" class="hload__spark" />
        <span v-else class="hload__spark is-none" />
        <span class="hload__value tnum">{{ text(r) }}</span>
      </RouterLink>
    </li>
    <li v-if="rest > 0" class="hload__rest">{{ t('projects.hostLoad.rest', { n: rest }) }}</li>
  </ul>
</template>

<style scoped>
.hload {
  flex: 1 0 auto;
  display: flex;
  flex-direction: column;
  margin: 0 -10px;
}

.hload li:not(.hload__rest) {
  flex: 1 0 max(40px, 200px / var(--hload-n));
  display: flex;
  max-height: 260px;
}

.hload__row {
  flex: 1;
  display: grid;
  grid-template-columns: auto minmax(90px, 210px) minmax(0, 1fr) 74px;
  align-items: center;
  gap: 12px;
  padding: 6px 10px;
  border-radius: 12px;
  font-size: 13px;
  transition: background 0.15s;
}

.hload__row:hover {
  background: var(--color-paper-white);
}

.hload__name {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
}

.hload__name b {
  overflow: hidden;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.hload__name small {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.hload__spark {
  align-self: stretch;
}

.hload__spark.is-none {
  align-self: center;
  border-top: 1px dashed var(--color-smoke-gray);
}

.hload__value {
  text-align: right;
  font-weight: 500;
}

.is-warn {
  --trend-color: var(--warn-mid);
}

.is-warn .hload__value {
  color: var(--warn-mid);
}

.is-crit {
  --trend-color: var(--status-crit);
}

.is-crit .hload__value {
  color: var(--status-crit);
}

.is-off .hload__value {
  font-weight: 400;
  color: var(--status-crit);
}

.hload__rest {
  padding: 6px 10px 0;
  font-size: 12px;
  color: var(--color-ash-gray);
}

@container (max-width: 420px) {
  .hload__row {
    grid-template-columns: auto minmax(0, 1fr) minmax(0, 1fr) 62px;
  }
}
</style>
