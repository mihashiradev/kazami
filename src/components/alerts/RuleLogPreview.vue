<script setup>
import { computed } from 'vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import { termMarker } from '@/lib/highlight'
import { wordPattern } from '@/lib/logwatch'
import { clock, stamp } from '@/lib/time'
import { t } from '@/i18n'

// Which lines of the last hours would match a log rule
const props = defineProps({
  rule: { type: Object, required: true },
  result: { type: Object, required: true }, // { total, counts, times, lines, query }
  busy: { type: Boolean, default: false },
})

const mark = computed(() => termMarker(props.rule.log.words.map((w) => ({ kind: 'regexp', any: [`(?i)${wordPattern(w)}`] }))))
const chart = computed(() => ({
  series: [{ name: t('alerts.log.linesName'), values: props.result.counts }],
  labels: props.result.times.map((ms) => clock(ms)),
}))
const link = computed(() => {
  const { level, type, host, name } = props.rule.log
  const lists = Object.fromEntries(Object.entries({ level, type, host, name }).filter(([, v]) => v.length).map(([k, v]) => [k, v.join(',')]))
  return { path: '/logs', query: { ...lists, ...(props.rule.project && { project: props.rule.project }), q: props.result.query } }
})
</script>

<template>
  <div class="rlp" :class="{ 'is-old': busy }">
    <strong v-if="result.total" class="rlp__state"><UiStatusDot status="warn" />{{ t('alerts.log.found', { n: result.total }, result.total) }}</strong>
    <strong v-else class="rlp__state"><UiStatusDot status="ok" />{{ t('alerts.log.notFound') }}</strong>
    <div v-if="result.total" class="rlp__chart">
      <TimeChart :series="chart.series" :labels="chart.labels" :decimals="0" :height="120" :colors="['var(--status-crit)']" />
    </div>
    <ul v-if="result.lines.length" class="rlp__lines">
      <li v-for="l in result.lines" :key="l.id">
        <span class="tnum">{{ stamp(l.ts, { sec: true }) }} · {{ l.src.host ? `${l.src.host} · ` : '' }}{{ l.src.name }}</span>
        <code><template v-for="(p, k) in mark(l.msg)" :key="k"><mark v-if="p.hit">{{ p.text }}</mark><template v-else>{{ p.text }}</template></template></code>
      </li>
    </ul>
    <RouterLink v-if="result.total" :to="link" target="_blank" class="rlp__all">{{ t('alerts.log.openAll') }}</RouterLink>
    <p class="rlp__note">{{ t('alerts.log.note') }}</p>
  </div>
</template>

<style scoped>
.rlp {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.rlp.is-old {
  opacity: 0.55;
}

.rlp__state {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 500;
}

.rlp__chart {
  padding: 10px 10px 4px;
  border-radius: 12px;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.rlp__lines {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.rlp__lines li {
  padding: 8px 10px;
  border-radius: 10px;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.rlp__lines span {
  display: block;
  margin-bottom: 3px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.rlp__lines code {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.rlp__lines mark {
  border-radius: 3px;
  color: inherit;
  background: var(--mark-bg);
}

.rlp__all {
  align-self: flex-start;
  font-size: 12.5px;
  color: var(--blue-accent);
}

.rlp__all:hover {
  text-decoration: underline;
}

.rlp__note {
  font-size: 12px;
  color: var(--color-ash-gray);
}
</style>
