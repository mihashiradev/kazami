<script setup>
import { computed, watch } from 'vue'
import { ScrollText, X } from 'lucide-vue-next'
import { useTelemetry } from '@/composables/useTelemetry'
import { useTimeSelection } from '@/composables/useTimeSelection'
import { duration } from '@/lib/format'
import { clock } from '@/lib/time'
import { t } from '@/i18n'

// Callout of the window selected on charts: "logs for this window" and reset.
// Without a selection, a quiet hint that you can drag across the charts with the mouse.
// query is the log explorer filters for this page (host, source).
const props = defineProps({
  query: { type: Object, default: () => ({}) },
  hint: { type: String, default: () => t('charts.selection.hint') },
})

const tel = useTelemetry()
const selection = useTimeSelection()

// When the period changes, point indexes mean a different time: reset the selection
watch(
  () => tel.state.period,
  () => (selection.value = null),
)

const range = computed(() => {
  const r = selection.value
  if (!r) return null
  const from = tel.timeAt(r.a)
  const to = tel.timeAt(r.b)
  return { from, to, minutes: Math.round((to - from) / 60000) }
})

const link = computed(() =>
  range.value
    ? { path: '/logs', query: { ...props.query, from: String(range.value.from), to: String(range.value.to) } }
    : { path: '/logs', query: props.query },
)
</script>

<template>
  <Transition name="sel-bar" mode="out-in">
    <div v-if="range" key="on" class="sel-bar is-on" role="status">
      <span class="sel-bar__range tnum">
        {{ clock(range.from) }} — {{ clock(range.to) }}
        <small>{{ duration(range.minutes) }}</small>
      </span>
      <RouterLink :to="link" class="sel-bar__go">
        <ScrollText :size="14" aria-hidden="true" />
        {{ t('charts.selection.logs') }}
      </RouterLink>
      <button type="button" class="sel-bar__x" :aria-label="t('charts.selection.clear')" @click="selection = null">
        <X :size="14" />
      </button>
    </div>
    <p v-else key="off" class="sel-bar__hint">
      {{ hint }} ·
      <RouterLink :to="link">{{ t('charts.selection.allLogs') }}</RouterLink>
    </p>
  </Transition>
</template>

<style scoped>
.sel-bar {
  position: sticky;
  bottom: 18px;
  z-index: 20;
  display: flex;
  align-items: center;
  gap: 6px;
  width: max-content;
  max-width: 100%;
  margin: 16px auto 0;
  padding: 5px 5px 5px 16px;
  border-radius: 9999px;
  font-size: 13px;
  color: var(--color-paper-white);
  background: var(--color-ink-black);
  box-shadow: var(--shadow-float);
}

.sel-bar__range {
  display: inline-flex;
  align-items: baseline;
  gap: 8px;
  margin-right: 6px;
}

.sel-bar__range small {
  font-size: 11.5px;
  color: rgb(255 255 255 / 0.55);
}

.sel-bar__go {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 14px;
  border-radius: 9999px;
  color: var(--color-ink-black);
  background: var(--color-paper-white);
  transition: transform 0.2s var(--ease-out);
}

.sel-bar__go:hover {
  transform: translateX(1px);
}

.sel-bar__x {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  color: rgb(255 255 255 / 0.7);
  transition: background 0.15s, color 0.15s;
}

.sel-bar__x:hover {
  color: #fff;
  background: rgb(255 255 255 / 0.12);
}

.sel-bar__hint {
  margin-top: 14px;
  font-size: 12px;
  text-align: center;
  color: var(--color-ash-gray);
}

.sel-bar__hint a {
  color: var(--color-slate-gray);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.sel-bar-enter-active,
.sel-bar-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.sel-bar-enter-from,
.sel-bar-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

@media (hover: none) {
  .sel-bar__hint {
    display: none;
  }
}
</style>
