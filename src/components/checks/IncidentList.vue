<script setup>
import { computed, ref } from 'vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { duration } from '@/lib/format'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// When the address did not answer: newest first
const props = defineProps({
  items: { type: Array, required: true }, // [{ at, till, text }]; till: null means still going on
  empty: { type: String, required: true },
  now: { type: String, default: () => t('checks.page.goingOn') },
})
const SHORT = 8
const all = ref(false)
const shown = computed(() => (all.value ? props.items : props.items.slice(0, SHORT)))
</script>

<template>
  <ol v-if="items.length" class="inc">
    <li v-for="i in shown" :key="`${i.at}${i.text}`">
      <UiStatusDot :status="i.till ? 'off' : 'crit'" />
      <b>{{ i.text }}</b>
      <time class="tnum" :datetime="new Date(i.at).toISOString()">{{ stamp(i.at) }}</time>
      <span class="tnum" :class="{ 'is-crit': !i.till }">{{ i.till ? t('checks.page.lasted', { v: duration((i.till - i.at) / 60_000) }) : now }}</span>
    </li>
  </ol>
  <p v-else class="inc-none">{{ empty }}</p>
  <button v-if="items.length > shown.length" type="button" class="inc-more" @click="all = true">{{ t('charts.timeline.more', { n: items.length - shown.length }) }}</button>
</template>

<style scoped>
.inc {
  margin: 0;
  padding: 0;
  list-style: none;
}

.inc li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto minmax(110px, auto);
  align-items: center;
  gap: 4px 12px;
  min-height: 40px;
  padding: 6px 0;
  font-size: 13px;
}

.inc li + li {
  border-top: 1px solid var(--line);
}

.inc b {
  font-weight: 500;
}

.inc time,
.inc li > span:last-child {
  color: var(--color-slate-gray);
}

.inc li > span:last-child {
  text-align: right;
}

.inc li > .is-crit:last-child {
  color: var(--crit-text);
}

.inc-none,
.inc-more {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.inc-more {
  margin-top: 6px;
}

.inc-more:hover {
  color: var(--color-ink-black);
}

@container (max-width: 560px) {
  .inc li {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .inc b {
    grid-column: 2 / -1;
  }

  .inc time {
    grid-column: 2;
  }
}
</style>
