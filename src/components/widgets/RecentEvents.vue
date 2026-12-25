<script setup>
import { computed } from 'vue'
import { BellOff, BellRing, CircleCheck, UserCheck } from 'lucide-vue-next'
import { useAlertHistory } from '@backend/alerting'
import { agoText } from '@/lib/format'
import { t } from '@/i18n'

const SHOWN = 5
// quiet — there were no events and there is no block: on the Overview the summary takes its place
defineProps({ quiet: { type: Boolean, default: false } })
const ICONS = { fired: BellRing, resolved: CircleCheck, acked: UserCheck, unacked: UserCheck }
const { items, ready } = useAlertHistory(() => ({}))
const events = computed(() =>
  items.value
    .filter((e) => e.type !== 'test')
    .slice(0, SHOWN)
    .map((e) => ({
      id: e.id,
      icon: ICONS[e.type] ?? BellOff,
      kind: e.type,
      text: [e.labels?.host, `${e.title ?? e.labels?.alertname ?? t('projects.event.alert')} ${t(`projects.event.${e.type}`)}`].filter(Boolean).join(': '),
      ago: agoText(e.ts),
    })),
)
</script>

<template>
  <section v-if="!quiet || !ready || events.length" class="events" :aria-label="t('widgets.events.title')">
    <h3 class="events__title">{{ t('widgets.events.title') }}</h3>
    <ul>
      <li v-for="e in events" :key="e.id">
        <RouterLink :to="{ path: '/alerts', query: { tab: 'history' } }" class="event">
          <component :is="e.icon" class="event__icon" :class="`is-${e.kind}`" />
          <span class="event__text" :title="e.text">{{ e.text }}</span>
          <span class="event__time">{{ e.ago }}</span>
        </RouterLink>
      </li>
    </ul>
    <p v-if="ready && !events.length" class="events__none">{{ t('widgets.events.none') }}</p>
  </section>
</template>

<style scoped>
.events__title {
  margin-bottom: 8px;
  font-size: 13px;
  font-weight: 500;
}

.event {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 28px;
  font-size: 13px;
  color: var(--color-slate-gray);
  transition: color 0.15s;
}

.event:hover {
  color: var(--color-ink-black);
}

.event__icon {
  width: 15px;
  height: 15px;
  flex: none;
  stroke-width: 1.6;
}

.event__text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.event__time {
  flex: none;
  font-size: 12px;
  color: var(--color-smoke-gray);
}

.events__none {
  font-size: 13px;
  color: var(--color-smoke-gray);
}
</style>
