<script setup>
import { computed, watch } from 'vue'
import { ScrollText, Workflow, X, ZoomIn } from 'lucide-vue-next'
import { useTimeSelection } from '@/composables/useTimeSelection'
import { duration } from '@/lib/format'
import { clock } from '@/lib/time'
import { t } from '@/i18n'

// Callout of the window selected on charts: zoom into it or open the logs for it, and reset.
// Without a selection, a quiet hint that you can drag across the charts with the mouse.
// points is the time of the chart points (@backend/hostPage), query the log filters of this page,
// traces the filters of its traces, null if it has no traces.
const props = defineProps({
  points: { type: Object, required: true },
  query: { type: Object, default: () => ({}) },
  traces: { type: Object, default: null },
})

const selection = useTimeSelection()

// When the period changes, point indexes mean a different time: reset the selection
watch(props.points.period, () => (selection.value = null))

function zoom() {
  const { from, to } = range.value
  selection.value = null
  props.points.zoom(from, to)
}

const range = computed(() => {
  const r = selection.value
  if (!r) return null
  const from = props.points.timeAt(r.a)
  const to = props.points.timeAt(r.b)
  return { from, to, minutes: Math.round((to - from) / 60000) }
})

const inWindow = (path, query) => ({ path, query: range.value ? { ...query, from: String(range.value.from), to: String(range.value.to) } : query })
const link = computed(() => inWindow('/logs', props.query))
const traceLink = computed(() => props.traces && inWindow('/traces', props.traces))
</script>

<template>
  <Transition name="sel-bar" mode="out-in">
    <div v-if="range" key="on" class="sel-bar is-on" role="status">
      <span class="sel-bar__range tnum">
        {{ clock(range.from) }} — {{ clock(range.to) }}
        <small>{{ duration(range.minutes) }}</small>
      </span>
      <button v-if="points.zoom" type="button" class="sel-bar__go" @click="zoom">
        <ZoomIn :size="14" aria-hidden="true" />
        {{ t('charts.selection.zoom') }}
      </button>
      <RouterLink v-if="points.logs" :to="link" class="sel-bar__go">
        <ScrollText :size="14" aria-hidden="true" />
        {{ t('charts.selection.logs') }}
      </RouterLink>
      <RouterLink v-if="traceLink" :to="traceLink" class="sel-bar__go">
        <Workflow :size="14" aria-hidden="true" />
        {{ t('charts.selection.traces') }}
      </RouterLink>
      <button type="button" class="sel-bar__x" :aria-label="t('charts.selection.clear')" @click="selection = null">
        <X :size="14" />
      </button>
    </div>
    <p v-else key="off" class="sel-bar__hint">
      {{ t(points.logs ? 'charts.selection.hint' : 'charts.selection.hintZoom') }}
      <template v-if="points.logs">·&nbsp;</template>
      <RouterLink v-if="points.logs" :to="link">{{ t('charts.selection.allLogs') }}</RouterLink>
      <template v-if="traceLink">&nbsp;·&nbsp;<RouterLink :to="traceLink">{{ t('charts.selection.allTraces') }}</RouterLink></template>
    </p>
  </Transition>
</template>

<style scoped>
.sel-bar {
  position: sticky;
  bottom: 44px; /* above the time axis of the chart panel */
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
  color: rgb(var(--on-ink) / 0.55);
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
  color: rgb(var(--on-ink) / 0.7);
  transition: background 0.15s, color 0.15s;
}

.sel-bar__x:hover {
  color: var(--color-paper-white);
  background: rgb(var(--on-ink) / 0.12);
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
