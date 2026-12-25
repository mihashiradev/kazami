<script setup>
import { computed } from 'vue'
import { CircleCheck } from 'lucide-vue-next'
import { useAlertHistory } from '@backend/alerting'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiFitList from '@/components/ui/UiFitList.vue'
import AlertList from './AlertList.vue'
import { useFleetState } from '@/composables/useFleetState'
import { agoText, timeAgo } from '@/lib/format'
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

// Below a short list, what ended recently. The first row is a heading
const past = useAlertHistory(() => ({}))
const over = computed(() => {
  const list = past.items.value.filter((e) => e.type === 'resolved')
  return list.length ? [{ id: 'head' }, ...list] : []
})
</script>

<template>
  <UiCard :variant="alerts.length ? 'peach' : 'mist'" class="alerts-card" :aria-label="t('nav.alerts')">
    <UiCardHeader :title="t('nav.alerts')">
      <UiLinkMore to="/alerts">{{ t('common.all') }}</UiLinkMore>
    </UiCardHeader>

    <UiEmpty v-if="!alerts.length" bare compact tone="ok" :icon="CircleCheck" :title="t('alerts.view.calmTitle')" :text="t('widgets.alerts.empty')" />

    <div v-if="alerts.length" class="ac__summary">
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
    <ul v-if="alerts.length" class="ac__legend">
      <li v-for="s in breakdown" :key="s.key">
        <span class="ac__swatch" :class="`is-${s.key}`" />
        {{ s.label }}
        <b class="tnum">{{ s.n }}</b>
      </li>
    </ul>

    <AlertList v-if="alerts.length" :alerts="alerts" :limit="4" class="ac__list" />

    <UiFitList v-if="over.length" :items="over" :row="30" :min="0" :least="2" :max="6" class="ac__over">
      <template #default="{ item: e }">
        <b v-if="e.id === 'head'">{{ t('widgets.alerts.recovered') }}</b>
        <RouterLink v-else :to="{ path: '/alerts', query: { tab: 'history' } }">
          <span>{{ e.title ?? e.labels?.alertname }}<template v-if="e.labels?.host"> · {{ e.labels.host }}</template></span>
          <time class="tnum">{{ agoText(e.ts) }}</time>
        </RouterLink>
      </template>
    </UiFitList>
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

.ac__over {
  font-size: 12.5px;
  color: var(--t-mid, var(--color-slate-gray));
}

.ac__over b {
  font-weight: 500;
  color: var(--t-ink, var(--color-ink-black));
}

.ac__over a {
  display: flex;
  justify-content: space-between;
  gap: 12px;
}

.ac__over a:hover {
  color: var(--t-ink, var(--color-ink-black));
}

.ac__over span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ac__over time {
  flex: none;
}
</style>
