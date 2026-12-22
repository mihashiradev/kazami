<script setup>
import { computed } from 'vue'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

const props = defineProps({
  alert: { type: Object, required: true },
})

const tone = computed(() => {
  if (props.alert.state === 'pending') return 'pending'
  return props.alert.severity === 'critical' ? 'crit' : 'warn'
})
</script>

<template>
  <RouterLink :to="alert.to" class="alert-row" :class="`is-${tone}`">
    <span class="alert-row__sev" aria-hidden="true" />
    <span class="alert-row__body">
      <span class="alert-row__name">{{ alert.name }}</span>
      <span class="alert-row__meta">{{ [alert.where, alert.where !== alert.host && alert.host, alert.value].filter(Boolean).join(' · ') }}</span>
    </span>
    <span class="alert-row__side">
      <span class="alert-row__state">{{ t(`widgets.alerts.state.${alert.state}`) }}</span>
      <span class="alert-row__time">{{ timeAgo(alert.sinceMin) }}</span>
    </span>
  </RouterLink>
</template>

<style scoped>
.alert-row {
  --sev: var(--sev-crit, var(--status-crit));
  display: flex;
  align-items: stretch;
  gap: 10px;
  padding: 10px 6px;
  margin: 0 -6px;
  border-radius: 10px;
  transition: background 0.15s;
}

.alert-row:hover {
  background: rgb(var(--lift) / 0.45);
}

.is-warn { --sev: var(--sev-warn, var(--status-warn)); }
.is-pending { --sev: var(--sev-pending, var(--status-warn)); }

.alert-row__sev {
  width: 3px;
  flex: none;
  border-radius: 9999px;
  background: var(--sev);
}

.is-pending .alert-row__sev {
  background: repeating-linear-gradient(to bottom, var(--sev) 0 3px, transparent 3px 6px);
}

.alert-row__body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.alert-row__name {
  font-size: 13px;
  font-weight: 500;
  line-height: 1.3;
}

.alert-row__meta {
  font-size: 12px;
  color: var(--t-mid, var(--color-slate-gray));
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.alert-row__side {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  flex: none;
}

.alert-row__state {
  padding: 0 7px;
  border-radius: 9999px;
  font-size: 11px;
  line-height: 18px;
  font-weight: 500;
  color: var(--sev);
  background: color-mix(in srgb, var(--sev) 12%, transparent);
}

.alert-row__time {
  font-size: 11px;
  color: var(--t-mid, var(--color-slate-gray));
}
</style>
