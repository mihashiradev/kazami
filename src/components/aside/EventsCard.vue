<script setup>
import { computed, ref } from 'vue'
import AsideCard from './AsideCard.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { timeAgo } from '@/lib/format'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// What happened, newest first. at: null means it is still going on, and when it started is unknown
const props = defineProps({
  events: { type: Array, required: true }, // [{ id, at, tone, text, detail, to }]
  empty: { type: String, required: true },
})
const SHORT = 5
const all = ref(false)
const shown = computed(() => (all.value ? props.events : props.events.slice(0, SHORT)))
const ago = (at) => timeAgo(Math.max(0, Math.round((Date.now() - at) / 60_000)))
</script>

<template>
  <AsideCard :title="t('containers.page.events')">
    <ol v-if="events.length">
      <li v-for="e in shown" :key="e.id">
        <UiStatusDot :status="e.tone" />
        <component :is="e.to ? 'RouterLink' : 'span'" :to="e.to">
          <b>{{ e.text }}</b>
          <small v-if="e.detail">{{ e.detail }}</small>
        </component>
        <time v-if="e.at != null" class="tnum" :datetime="new Date(e.at).toISOString()" :title="stamp(e.at, { sec: true })">{{ ago(e.at) }}</time>
        <time v-else>{{ t('charts.now') }}</time>
      </li>
    </ol>
    <p v-else>{{ empty }}</p>
    <button v-if="events.length > shown.length" type="button" class="acard__more" @click="all = true">{{ t('charts.timeline.more', { n: events.length - shown.length }) }}</button>
  </AsideCard>
</template>

<style scoped>
ol {
  margin: 0;
  padding: 0;
  list-style: none;
}

li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 0 10px;
  align-items: baseline;
  padding: 7px 0;
  font-size: 13px;
}

li + li {
  border-top: 1px solid var(--line);
}

b {
  font-weight: 500;
  overflow-wrap: anywhere;
}

small,
time {
  font-size: 12px;
  color: var(--color-slate-gray);
}

small {
  display: block;
  margin-top: 1px;
  overflow-wrap: anywhere;
}

a:hover b {
  text-decoration: underline;
  text-underline-offset: 3px;
}

p {
  font-size: 13px;
  color: var(--color-slate-gray);
}
</style>
