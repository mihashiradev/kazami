<script setup>
import { BellRing, CircleCheck, Unplug } from 'lucide-vue-next'
import { EVENTS } from '@/data/mock'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

const icons = { alert: BellRing, resolved: CircleCheck, agent: Unplug }
</script>

<template>
  <section class="events" :aria-label="t('widgets.events.title')">
    <h3 class="events__title">{{ t('widgets.events.title') }}</h3>
    <ul>
      <li v-for="e in EVENTS" :key="e.id">
        <RouterLink to="/alerts" class="event">
          <component :is="icons[e.kind]" class="event__icon" />
          <span class="event__text">{{ e.text }}</span>
          <span class="event__time">{{ timeAgo(e.min) }}</span>
        </RouterLink>
      </li>
    </ul>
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
</style>
