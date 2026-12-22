<script setup>
import { computed } from 'vue'
import { useWidgetLogs } from '@backend/dashboards'
import { substitute } from '@/lib/dashboards/widgets'
import { clockSec } from '@/lib/time'
import { t } from '@/i18n'

// Latest log lines by filter: level, host ($host is allowed), source type, text.
const props = defineProps({
  options: { type: Object, default: () => ({}) },
  vars: { type: Object, default: () => ({}) },
})

const { lines, ready, failed } = useWidgetLogs(() => props.options, () => props.vars)
const host = computed(() => substitute(props.options.host ?? '', props.vars ?? {}))

const link = computed(() => ({
  path: '/logs',
  query: {
    host: host.value && host.value !== '.*' ? host.value : undefined,
    level: props.options.levels?.length ? props.options.levels.join(',') : undefined,
    type: props.options.type || undefined,
    q: props.options.text || undefined,
  },
}))
</script>

<template>
  <div class="wlogs">
    <p v-if="failed" class="wlogs__empty">{{ failed }}</p>
    <ol v-else-if="lines.length">
      <li v-for="l in lines" :key="l.id" :class="`is-${l.level}`">
        <span class="tnum">{{ clockSec(l.ts) }}</span>
        <span class="wlogs__src">{{ [l.src.host ?? l.src.via, l.src.name].filter(Boolean).join(' · ') }}</span>
        <span class="wlogs__msg" :title="l.msg">{{ l.msg }}</span>
      </li>
    </ol>
    <p v-else-if="ready" class="wlogs__empty">{{ t('dashboards.w.logsEmpty') }}</p>
    <RouterLink :to="link" class="wlogs__more">{{ t('dashboards.w.openLogs') }}</RouterLink>
  </div>
</template>

<style scoped>
.wlogs {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}

ol {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 0;
  overflow: auto;
  list-style: none;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
}

li {
  display: grid;
  grid-template-columns: 62px minmax(80px, 30%) minmax(0, 1fr);
  gap: 10px;
  padding: 3px 6px;
  border-left: 2px solid transparent;
  white-space: nowrap;
}

li span {
  overflow: hidden;
  text-overflow: ellipsis;
}

li span:first-child,
.wlogs__src {
  color: var(--color-ash-gray);
}

li.is-error {
  border-left-color: var(--status-crit);
  background: rgb(204 74 54 / 0.05);
}

li.is-error .wlogs__msg {
  color: var(--crit-deep);
}

li.is-warn {
  border-left-color: var(--status-warn);
}

.wlogs__empty {
  display: grid;
  flex: 1;
  place-items: center;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.wlogs__more {
  align-self: flex-end;
  margin-top: 6px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.wlogs__more:hover {
  color: var(--color-ink-black);
}
</style>
