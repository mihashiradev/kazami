<script setup>
import { computed, ref } from 'vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { useProcesses } from '@backend/processes'
import { useTimeSelection } from '@/composables/useTimeSelection'
import { bytesText, num } from '@/lib/format'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Who was loading the machine: a continuation of the CPU and memory lanes on the same time axis.
// Select a spike with the mouse to get the list for that window; without a selection, the last minutes of the period.
const props = defineProps({
  host: { type: String, required: true },
  container: { type: String, default: '' }, // only the processes of this container
  points: { type: Object, required: true },
  until: { type: Number, default: null }, // the host went silent at this time: the last minutes are those before that
})

const LAST = 5 * 60_000
const SHOW = 8
const selection = useTimeSelection()
const by = ref('cpu')
const all = ref(false)

const span = computed(() => {
  const n = props.points.tips.value.length
  if (!n) return null
  const r = selection.value
  if (r) return { from: props.points.timeAt(r.a), to: props.points.timeAt(r.b), picked: true }
  const to = Math.min(props.points.timeAt(n - 1), props.until ?? Infinity)
  return { from: to - LAST, to, picked: false }
})
const { ready, busy, failed, state, items } = useProcesses(() => span.value && { host: props.host, container: props.container || undefined, from: span.value.from, to: span.value.to })

const BY = [
  { value: 'cpu', label: 'CPU' },
  { value: 'memory', label: t('hosts.chart.memory') },
]
const sorted = computed(() => [...items.value].sort((a, b) => (b[by.value] ?? 0) - (a[by.value] ?? 0)))
const rows = computed(() => {
  const most = sorted.value[0]?.[by.value] || 1
  return (all.value ? sorted.value : sorted.value.slice(0, SHOW)).map((p) => ({
    ...p,
    key: [p.process, p.command, p.container, p.service].join('|'),
    share: Math.max(0.01, (p[by.value] ?? 0) / most),
    disk: p.read == null && p.write == null ? null : (p.read ?? 0) + (p.write ?? 0),
  }))
})
const hasDisk = computed(() => items.value.some((p) => p.read != null || p.write != null))
/** For a container with one program the list would repeat its charts */
const needed = computed(() => !props.container || items.value.length > 1)
const when = computed(() => (span.value?.picked ? `${stamp(span.value.from)} — ${stamp(span.value.to)}` : t(props.until ? 'charts.processes.before' : 'charts.processes.recent')))
const note = computed(() => {
  if (state.value === '') return t('charts.processes.old')
  if (state.value === 'off') return t('charts.processes.off')
  if (items.value.length) return ''
  return t(span.value?.picked || props.until ? 'charts.processes.noneThen' : 'charts.processes.none')
})
</script>

<template>
  <section v-if="ready && needed" class="pl" :class="{ 'is-busy': busy }">
    <div class="pl__info">
      <h3>{{ t('charts.processes.title') }}</h3>
      <p v-if="!note" class="pl__when tnum" :class="{ 'is-picked': span?.picked }">{{ when }}</p>
      <UiSegmented v-if="!note && rows.length > 1" v-model="by" :options="BY" size="sm" :label="t('charts.processes.sort')" />
    </div>

    <p v-if="failed || note" class="pl__note" :class="{ 'is-error': failed }">{{ failed || note }}</p>
    <div v-else class="pl__body">
      <ul class="tnum">
        <li v-for="p in rows" :key="p.key" class="pl__row" :class="{ 'has-disk': hasDisk, 'is-inside': container }">
          <span class="pl__name" :title="p.command || p.process">
            <b>{{ p.process === 'other' ? t('charts.processes.other') : p.process }}</b>
            <small v-if="p.count > 1">× {{ num(p.count) }}</small>
            <em v-if="p.command">{{ p.command }}</em>
          </span>
          <span v-if="!container" class="pl__where">
            <RouterLink v-if="p.container" :to="`/hosts/${host}/containers/${p.container}`">{{ p.container }}</RouterLink>
            <span v-else :title="p.service && t('charts.processes.unit')">{{ p.service || t('charts.processes.system') }}</span>
          </span>
          <span class="pl__bar"><i :style="{ width: `${p.share * 100}%` }" :class="`is-${by}`" /></span>
          <span class="pl__num" :class="{ 'is-on': by === 'cpu' }">{{ p.cpu == null ? '—' : `${num(p.cpu, 1)} %` }}</span>
          <span class="pl__num" :class="{ 'is-on': by === 'memory' }">{{ p.memory == null ? '—' : bytesText(p.memory) }}</span>
          <span v-if="hasDisk" class="pl__num" :title="t('charts.processes.disk')">{{ p.disk == null ? '—' : t('charts.processes.perSec', { v: bytesText(p.disk) }) }}</span>
        </li>
      </ul>
      <p class="pl__foot">
        <button v-if="items.length > SHOW" type="button" @click="all = !all">{{ all ? t('charts.processes.less') : t('charts.processes.more', items.length - SHOW) }}</button>
        <span>{{ t('charts.processes.units') }}</span>
      </p>
    </div>
  </section>
</template>

<style scoped>
.pl {
  display: grid;
  grid-template-columns: 208px minmax(0, 1fr);
  margin: 26px 0 10px;
}

.pl__info {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
  padding-right: 16px;
}

.pl__info h3 {
  font-size: 15px;
  font-weight: 500;
}

.pl__when {
  margin-bottom: 7px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.pl__when.is-picked {
  color: var(--color-ink-black);
}

.pl__note {
  align-self: center;
  padding-right: 12px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.pl__note.is-error {
  color: var(--status-crit);
}

.pl__body {
  min-width: 0;
  margin-right: 14px;
  transition: opacity 0.15s;
}

.pl.is-busy .pl__body {
  opacity: 0.6;
}

.pl__row {
  display: grid;
  grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr) minmax(40px, 1.1fr) 68px 72px;
  align-items: center;
  gap: 14px;
  min-height: 30px;
  font-size: 13px;
}

.pl__row.has-disk {
  grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr) minmax(40px, 0.8fr) 68px 72px 84px;
}

/* On a container page the place is the same for all, so there is no column */
.pl__row.is-inside {
  grid-template-columns: minmax(0, 1.25fr) minmax(40px, 1.6fr) 68px 72px;
}

.pl__row.is-inside.has-disk {
  grid-template-columns: minmax(0, 1.25fr) minmax(40px, 1.2fr) 68px 72px 84px;
}

.pl__row + .pl__row {
  border-top: 1px solid var(--line);
}

.pl__name {
  display: flex;
  align-items: baseline;
  gap: 7px;
  min-width: 0;
  white-space: nowrap;
}

.pl__name b {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
}

.pl__name small {
  flex: none;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.pl__name em {
  min-width: 0;
  overflow: hidden;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  font-style: normal;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.pl__where {
  overflow: hidden;
  font-size: 12.5px;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

.pl__where a {
  color: var(--color-ink-black);
}

.pl__where a:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.pl__bar {
  height: 6px;
  border-radius: 3px;
}

.pl__bar i {
  display: block;
  height: 100%;
  border-radius: 3px;
  background: var(--series-1);
  opacity: 0.8;
  transition: width 0.3s var(--ease-out);
}

.pl__bar .is-memory {
  background: var(--series-2);
}

.pl__num {
  text-align: right;
  color: var(--color-slate-gray);
  white-space: nowrap;
}

.pl__num.is-on {
  font-weight: 500;
  color: var(--color-ink-black);
}

.pl__foot {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 4px 16px;
  padding-top: 8px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.pl__foot button {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.pl__foot button:hover {
  color: var(--color-ink-black);
}

@container (max-width: 680px) {
  .pl {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
  }

  .pl__info {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    padding-right: 12px;
  }

  .pl__when {
    grid-column: 1;
    margin: 0;
  }

  .pl__info > :last-child:not(.pl__when, h3) {
    grid-area: 1 / 2 / span 2;
  }

  /* Name and place in two lines, the bar under them */
  .pl__row,
  .pl__row.has-disk,
  .pl__row.is-inside,
  .pl__row.is-inside.has-disk {
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 0 12px;
    padding: 7px 0;
  }

  .pl__name {
    grid-area: 1 / 1;
  }

  .pl__where {
    grid-area: 2 / 1;
  }

  .pl__bar {
    grid-area: 3 / 1 / auto / -1;
    height: 4px;
    margin-top: 6px;
  }

  .pl__num {
    grid-row: 1;
  }

  .pl__row.has-disk .pl__num:last-child {
    grid-area: 2 / 2 / auto / -1;
    font-size: 12px;
  }
}
</style>
