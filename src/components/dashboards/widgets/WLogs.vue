<script setup>
import { computed } from 'vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { LEVELS } from '@/lib/logFields'
import { LOG_SOURCES, logMatrix, scanLogs } from '@/lib/logStore'
import { substitute } from '@/lib/dashboards/widgets'
import { clockSec } from '@/lib/time'
import { t } from '@/i18n'

// Latest log lines by filter: level, host ($host is allowed), source type, text.
const props = defineProps({
  options: { type: Object, default: () => ({}) },
  vars: { type: Object, default: () => ({}) },
})

const tel = useTelemetry()
const host = computed(() => substitute(props.options.host ?? '', props.vars))

const result = computed(() => {
  void tel.state.anchor
  const M = logMatrix(tel)
  const o = props.options
  const re = host.value && host.value !== '.*' ? new RegExp(`^(?:${host.value})$`) : null
  const sources = LOG_SOURCES.filter((s) => (!re || re.test(s.host ?? '')) && (!o.type || s.type === o.type) && (!o.project || o.project === 'all' || s.project?.id === o.project))
  const levels = o.levels?.length ? o.levels : LEVELS
  return scanLogs(M, {
    sources,
    levelMask: LEVELS.map((l) => levels.includes(l)),
    text: o.text ?? '',
    from: M.start,
    to: M.end,
    limit: Number(o.limit) || 50,
    budget: 40000,
  })
})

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
    <ol v-if="result.lines.length">
      <li v-for="l in result.lines" :key="l.id" :class="`is-${l.level}`">
        <span class="tnum">{{ clockSec(l.ts) }}</span>
        <span class="wlogs__src">{{ l.src.host ?? l.src.via }} · {{ l.src.name }}</span>
        <span class="wlogs__msg" :title="l.msg">{{ l.msg }}</span>
      </li>
    </ol>
    <p v-else class="wlogs__empty">{{ t('dashboards.w.logsEmpty') }}</p>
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
  color: #8f2f21;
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
