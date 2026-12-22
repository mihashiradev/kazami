<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import { metricOf, useFleetState } from '@/composables/useFleetState'
import { metricValue } from '@/lib/format'
import { levelOf, limitsFor, metricInfo } from '@/lib/metrics'
import { t } from '@/i18n'

// Ranking of hosts by a reading: the bar is the value, the notch is the warning threshold
const props = defineProps({ options: { type: Object, required: true } })
const { online } = useFleetState()

const metric = computed(() => metricInfo(props.options.metric))
const rows = computed(() => {
  const m = metric.value
  return online.value
    .filter((r) => metricOf(r, m.key) != null && (!props.options.project || props.options.project === 'all' || r.project.id === props.options.project))
    .map((r) => {
      const h = r.host
      const v = metricOf(r, m.key)
      const lim = limitsFor(m, h)
      // Load avg is measured against the number of cores, the rest from the scale maximum
      const max = m.max ?? (lim ? lim.crit * 1.25 : 1)
      return { h, v, pct: Math.min(100, ((v ?? 0) / max) * 100), warn: lim ? (lim.warn / max) * 100 : null, level: levelOf(v, m, h) }
    })
    .sort((a, b) => (b.pct ?? 0) - (a.pct ?? 0))
    .slice(0, Number(props.options.count) || 5)
})
</script>

<template>
  <UiCard class="top" :aria-label="t('overview.w.topHosts.aria', { metric: metric.label })">
    <UiCardHeader :title="t('overview.catalog.titles.topHosts', { metric: metric.label })">
      <span class="top__unit">{{ metric.key === 'load' ? t('overview.w.topHosts.ofCores') : metric.unit }}</span>
    </UiCardHeader>
    <ol class="top__list">
      <li v-for="r in rows" :key="r.h.id">
        <RouterLink :to="`/hosts/${r.h.id}`" class="row">
          <span class="row__name">{{ r.h.id }}</span>
          <span class="row__val tnum" :class="`is-${r.level}`">{{ metricValue(r.v, metric) }}</span>
          <span class="row__bar">
            <span class="row__fill" :class="`is-${r.level}`" :style="{ width: `${r.pct}%` }" />
            <span v-if="r.warn != null" class="row__mark" :style="{ left: `${r.warn}%` }" />
          </span>
        </RouterLink>
      </li>
    </ol>
    <p v-if="!rows.length" class="top__empty">{{ t('overview.w.topHosts.empty') }}</p>
    <UiLinkMore to="/hosts" class="top__more">{{ t('overview.w.topHosts.all') }}</UiLinkMore>
  </UiCard>
</template>

<style scoped>
.top {
  gap: 10px;
}

.top__unit {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.top__list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 5px 10px;
  font-size: 13.5px;
}

.row__name {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.row:hover .row__name {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.row__val {
  font-weight: 500;
}

.row__val.is-warn {
  color: var(--warn-mid);
}

.row__val.is-crit {
  color: var(--crit-text);
}

.row__bar {
  position: relative;
  grid-column: 1 / -1;
  height: 6px;
  border-radius: 3px;
  background: var(--line);
}

.row__fill {
  position: absolute;
  inset: 0 auto 0 0;
  border-radius: 3px;
  background: var(--color-ink-black);
  opacity: 0.75;
  transition: width 0.5s var(--ease-out);
}

.row__fill.is-warn {
  background: var(--status-warn);
  opacity: 1;
}

.row__fill.is-crit {
  background: var(--status-crit);
  opacity: 1;
}

.row__mark {
  position: absolute;
  top: -2px;
  bottom: -2px;
  width: 1.5px;
  background: var(--color-slate-gray);
}

.top__empty {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.top__more {
  margin-top: auto;
}
</style>
