<script setup>
import { computed, ref } from 'vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// What happened to the container: starts, crashes, out of memory. Newest first
const props = defineProps({ events: { type: Array, required: true } }) // [{ at, tone, text, detail }]
const PAGE = 12
const all = ref(false)
const shown = computed(() => (all.value ? props.events : props.events.slice(0, PAGE)))
</script>

<template>
  <section class="cevents">
    <h2>{{ t('containers.page.events') }}</h2>
    <ol v-if="events.length">
      <li v-for="(e, i) in shown" :key="`${e.at}-${i}`">
        <UiStatusDot :status="e.tone" />
        <time class="tnum" :datetime="new Date(e.at).toISOString()">{{ stamp(e.at, { sec: true }) }}</time>
        <span>{{ e.text }}<small v-if="e.detail">{{ e.detail }}</small></span>
      </li>
    </ol>
    <p v-else>{{ t('containers.page.noEvents') }}</p>
    <button v-if="events.length > shown.length" type="button" class="cevents__more" @click="all = true">
      {{ t('hosts.showMore', { n: events.length - shown.length, total: events.length }) }}
    </button>
  </section>
</template>

<style scoped>
.cevents {
  margin-top: 28px;
}

.cevents h2 {
  margin-bottom: 12px;
  font-size: 16px;
  font-weight: 500;
}

.cevents ol {
  padding: 6px 16px;
  margin: 0;
  list-style: none;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.cevents li {
  display: grid;
  grid-template-columns: auto minmax(96px, auto) minmax(0, 1fr);
  gap: 12px;
  align-items: baseline;
  padding: 8px 0;
  font-size: 13px;
}

.cevents li + li {
  border-top: 1px solid var(--line);
}

.cevents time {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.cevents small {
  display: block;
  margin-top: 2px;
  font-family: ui-monospace, 'SF Mono', 'Cascadia Code', Menlo, Consolas, monospace;
  font-size: 12px;
  color: var(--color-slate-gray);
  overflow-wrap: anywhere;
}

.cevents p,
.cevents__more {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.cevents__more {
  margin-top: 10px;
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
