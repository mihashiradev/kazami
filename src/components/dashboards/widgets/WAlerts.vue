<script setup>
import { computed } from 'vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import { ALERTS } from '@/data/mock'
import { sortAlerts } from '@/lib/fleet'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

// Alerts: firing above pending, critical above warnings.
const props = defineProps({ options: { type: Object, default: () => ({}) } })

const rows = computed(() =>
  sortAlerts(
    ALERTS.filter((a) => !props.options.state || props.options.state === 'all' || a.state === props.options.state).filter(
      (a) => !props.options.project || props.options.project === 'all' || a.project === props.options.project,
    ),
  ),
)
</script>

<template>
  <ul v-if="rows.length" class="walerts">
    <li v-for="a in rows" :key="a.id">
      <RouterLink :to="`/hosts/${a.host}`" class="walerts__row">
        <UiStatusDot :status="a.severity === 'critical' ? 'crit' : 'warn'" />
        <span class="walerts__text">
          <b>{{ a.name }}</b>
          <small>{{ a.host }} · {{ a.value }}</small>
        </span>
        <span class="walerts__meta">
          <UiBadge :tone="a.state === 'firing' ? 'crit' : 'warn'">{{ a.state }}</UiBadge>
          <small>{{ timeAgo(a.sinceMin) }}</small>
        </span>
      </RouterLink>
    </li>
  </ul>
  <p v-else class="walerts__empty">{{ t('dashboards.w.alertsEmpty') }}</p>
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
  border-top: 1px solid #efeff1;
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
