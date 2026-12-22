<script setup>
import { computed } from 'vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import AlertList from './AlertList.vue'
import { useFleetState } from '@/composables/useFleetState'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

const { alerts, firing, pending } = useFleetState()
const breakdown = computed(() =>
  [
    { key: 'crit', label: t('widgets.alerts.critical'), n: firing.value.filter((a) => a.severity === 'critical').length },
    { key: 'warn', label: t('widgets.alerts.warning'), n: firing.value.filter((a) => a.severity !== 'critical').length },
    { key: 'pending', label: t('widgets.alerts.pending'), n: pending.value.length },
  ].filter((s) => s.n),
)
const last = computed(() => (firing.value.length ? Math.min(...firing.value.map((a) => a.sinceMin)) : null))
</script>

<template>
  <UiCard variant="peach" class="alerts-card" :aria-label="t('nav.alerts')">
    <UiCardHeader :title="t('nav.alerts')">
      <UiLinkMore to="/alerts">{{ t('common.all') }}</UiLinkMore>
    </UiCardHeader>

    <div class="ac__summary">
      <div class="ac__num tnum">
        {{ firing.length }}<span>{{ t('widgets.alerts.active', firing.length) }}</span>
      </div>
      <span v-if="last != null" class="ac__last">{{ t('widgets.alerts.last', { ago: timeAgo(last) }) }}</span>
    </div>

    <div v-if="breakdown.length" class="ac__bar" role="img" :aria-label="breakdown.map((s) => `${s.label}: ${s.n}`).join(', ')">
      <span
        v-for="(s, i) in breakdown"
        :key="s.key"
        class="ac__seg"
        :class="`is-${s.key}`"
        :style="{ flexGrow: s.n, animationDelay: `${i * 80}ms` }"
      />
    </div>
    <ul class="ac__legend">
      <li v-for="s in breakdown" :key="s.key">
        <span class="ac__swatch" :class="`is-${s.key}`" />
        {{ s.label }}
        <b class="tnum">{{ s.n }}</b>
      </li>
    </ul>

    <AlertList :alerts="alerts" :limit="4" class="ac__list" />
  </UiCard>
</template>

<style scoped>
.alerts-card {
  --sev-crit: var(--peach-ink);
  --sev-warn: var(--peach-accent);
  --sev-pending: var(--peach-accent);
  gap: 14px;
}

.ac__summary {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.ac__num {
  font-size: 34px;
  font-weight: 500;
  letter-spacing: -0.8px;
  line-height: 1;
}

.ac__num span {
  margin-left: 8px;
  font-size: 14px;
  font-weight: 450;
  letter-spacing: 0;
  color: var(--peach-mid);
}

.ac__last {
  font-size: 12.5px;
  color: var(--peach-mid);
}

.ac__bar {
  display: flex;
  gap: 3px;
  height: 8px;
}

.ac__seg {
  border-radius: 9999px;
  transform-origin: left;
  animation: ac-grow 0.6s var(--ease-out) both;
}

.is-crit { background: var(--sev-crit); }
.is-warn { background: var(--sev-warn); }
.is-pending {
  background: repeating-linear-gradient(135deg, var(--sev-pending) 0 3px, transparent 3px 6px);
  box-shadow: inset 0 0 0 1px var(--sev-pending);
}

@keyframes ac-grow {
  from { transform: scaleX(0); opacity: 0; }
}

.ac__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  margin-top: -4px;
  font-size: 12px;
  color: var(--peach-mid);
}

.ac__legend li {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.ac__legend b {
  font-weight: 500;
  color: var(--peach-ink);
}

.ac__swatch {
  width: 8px;
  height: 8px;
  border-radius: 3px;
}

.ac__list {
  margin-top: 2px;
}
</style>
