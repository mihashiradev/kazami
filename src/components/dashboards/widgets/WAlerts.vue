<script setup>
import { computed } from 'vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import { useAlerting } from '@backend/alerting'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

// Alerts: firing above pending, critical above warnings.
const props = defineProps({ options: { type: Object, default: () => ({}) } })
const { active, ready } = useAlerting()

const RANK = { critical: 0, warning: 1 }
const rows = computed(() => {
  const { state = 'all', project = 'all' } = props.options
  return active.value
    .filter((a) => (state === 'all' || a.state === state) && (project === 'all' || a.project === project))
    .sort((a, b) => Number(b.state === 'firing') - Number(a.state === 'firing') || (RANK[a.rule.severity] ?? 2) - (RANK[b.rule.severity] ?? 2) || b.since - a.since)
})
const ago = (ms) => timeAgo(Math.round((Date.now() - ms) / 60000))
</script>

<template>
  <ul v-if="rows.length" class="walerts">
    <li v-for="a in rows" :key="a.key">
      <RouterLink :to="a.labels.host ? `/hosts/${a.labels.host}` : '/alerts'" class="walerts__row">
        <UiStatusDot :status="a.rule.severity === 'critical' ? 'crit' : 'warn'" />
        <span class="walerts__text">
          <b>{{ a.rule.name }}</b>
          <small>{{ [a.labels.host, a.labels.container, a.valueText].filter(Boolean).join(' · ') }}</small>
        </span>
        <span class="walerts__meta">
          <UiBadge :tone="a.state === 'firing' ? 'crit' : 'warn'">{{ t(`widgets.alerts.state.${a.state}`) }}</UiBadge>
          <small>{{ ago(a.since) }}</small>
        </span>
      </RouterLink>
    </li>
  </ul>
  <p v-else-if="ready" class="walerts__empty">{{ t('dashboards.w.alertsEmpty') }}</p>
</template>

<style scoped>
.walerts {
  height: 100%;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}

.walerts li + li {
  border-top: 1px solid var(--line-soft);
}

.walerts__row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 4px;
  border-radius: 8px;
  transition: background 0.12s;
}

.walerts__row:hover {
  background: var(--fog, #fafafb);
}

.walerts__text {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.walerts__text b {
  font-size: 13px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.walerts__text small,
.walerts__meta small {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.walerts__meta {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  white-space: nowrap;
}

.walerts__empty {
  display: grid;
  place-items: center;
  height: 100%;
  font-size: 13px;
  color: var(--status-ok);
}
</style>
