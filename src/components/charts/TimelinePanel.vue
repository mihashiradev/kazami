<script setup>
import { computed, ref } from 'vue'
import LaneChart from '@/components/charts/LaneChart.vue'
import { useCrosshair } from '@/composables/useCrosshair'
import { useElementSize } from '@/composables/useElementSize'
import { bytesMb, num } from '@/lib/format'
import { headAt, indexOf, lookBack } from '@/lib/lanes'
import { roundTimes } from '@/lib/time'
import { t } from '@/i18n'

// A service, container or host over time: state, readings and logs one under another on one axis.
// The cursor is shared: you see what happened to everything else at the moment of the failure
const props = defineProps({
  groups: { type: Array, required: true }, // [{ key, title, note?, legend?, lanes }], lanes come from lib/lanes
  states: { type: Array, default: () => [] }, // [{ id, name, to?, label, parts }]
  stateTitle: { type: String, default: () => t('services.list.state') },
  incident: { type: Object, default: null }, // { at, tone }
  points: { type: Object, required: true },
})
defineEmits(['containers'])

const MAX = 5
const hover = useCrosshair()
const axis = ref(null)
const { width } = useElementSize(axis)

const count = computed(() => props.points.tips.value.length)
const start = computed(() => props.points.timeAt(0))
const end = computed(() => props.points.timeAt(count.value - 1))
const share = (ms) => (ms - start.value) / (end.value - start.value)
const ticks = computed(() => roundTimes(start.value, end.value, Math.max(2, Math.floor(width.value / 110))).map((x) => ({ ...x, x: share(x.ms) * width.value })).filter((x) => x.x > 16 && x.x < width.value - 16))
const cursor = computed(() => (hover.value == null || hover.value >= count.value ? null : { x: (hover.value / (count.value - 1)) * width.value, text: props.points.tips.value[hover.value] }))
const zone = computed(() => (props.incident ? { x: Math.max(0, Math.min(1, share(props.incident.at))), tone: props.incident.tone } : null))
const compared = computed(() => props.groups.some((g) => g.lanes.some((l) => l.prev)))
const week = computed(() => lookBack(end.value - start.value) > 86_400_000)

/** The point under the cursor, or the last one without it. The agent may not have sent the freshest points yet */
function index(lane) {
  if (hover.value != null && hover.value < count.value) return indexOf(lane, hover.value, count.value)
  const last = lane.series[0].values.length - 1
  for (let i = last; i >= Math.max(0, last - 2); i--) if (lane.series.some((s) => s.values[i] != null)) return i
  return last
}
const show = (lane, v) => (v == null ? '—' : lane.bytes ? bytesMb(v) : num(v, lane.decimals))
const swatch = (lane, k) => lane.colors?.[k] ?? `var(--series-${(k % 5) + 1})`

/** The number on the left. For logs without a cursor, the total for the period */
function headOf(lane) {
  const i = index(lane)
  if (lane.total && hover.value == null) return { value: num(lane.total.value), unit: lane.total.label, level: lane.total.level, sub: lane.sub }
  const { value, name } = headAt(lane, i)
  const past = lane.prev && t(week.value ? 'charts.timeline.weekAgo' : 'charts.timeline.yesterday', { v: show(lane, lane.prev[i]) })
  return {
    value: show(lane, value),
    unit: lane.bytes || value == null ? '' : lane.unit,
    level: lane.levelOf?.(value) ?? (hover.value == null ? lane.level : 'ok') ?? 'ok',
    sub: [lane.head === 'max' && lane.series.length > 1 && name, lane.subOf?.(value), !lane.total && lane.sub, past].filter(Boolean).join(' · '),
  }
}

const NAMES = 5 // names in the label; the rest are in the tooltip under the cursor
const rows = computed(() => props.groups.map((g) => ({ ...g, lanes: g.lanes.map((lane) => ({ lane, head: lane.kind === 'mirror' ? null : headOf(lane), at: index(lane), names: lane.series.length > 1 && !g.legend?.length ? lane.series.slice(0, NAMES) : [] })) })))
</script>

<template>
  <section class="tl" :aria-label="t('charts.timeline.aria')">
    <div v-if="states.length" class="tl__states">
      <div v-for="(s, k) in states.slice(0, MAX)" :key="s.id" class="tl__row">
        <span class="tl__state">
          <template v-if="states.length === 1">{{ stateTitle }}</template>
          <RouterLink v-else :to="s.to">{{ s.name }}</RouterLink>
        </span>
        <div class="tl__strip" role="img" :aria-label="`${s.name}: ${s.label}`">
          <i v-for="p in s.parts" :key="p.from" :class="`is-${p.tone}`" :style="{ flexGrow: p.to - p.from }" />
        </div>
        <button v-if="k === MAX - 1 && states.length > MAX" type="button" class="tl__more" @click="$emit('containers')">{{ t('charts.timeline.more', { n: states.length - MAX }) }}</button>
      </div>
    </div>

    <section v-for="(g, n) in rows" :id="g.title ? `sec-${g.key}` : null" :key="g.key" class="tl__group" :data-sec="g.title ? g.key : null">
      <header v-if="g.title" class="tl__head">
        <h2>{{ g.title }}</h2>
        <span v-if="g.note">{{ g.note }}</span>
        <ul v-if="g.legend?.length" class="tl__legend">
          <li v-for="(name, k) in g.legend" :key="name"><i :style="{ background: `var(--series-${(k % 5) + 1})` }" />{{ name }}</li>
        </ul>
        <span v-if="n === 0 && compared" class="tl__prev"><i />{{ t(week ? 'charts.timeline.weekAgoLegend' : 'charts.timeline.yesterdayLegend') }}</span>
      </header>

      <div v-for="{ lane, head, at, names } in g.lanes" :key="lane.id" class="tl__row tl__lane">
        <div class="tl__info">
          <h3>{{ lane.title }}</h3>
          <p v-if="!head" class="tl__pair tnum">
            <span v-for="(s, k) in lane.series" :key="s.name"><i :style="{ background: swatch(lane, k) }" />{{ s.name }}<b>{{ show(lane, s.values[at]) }}</b></span>
            <small>{{ lane.unit }}</small>
          </p>
          <template v-else>
            <p class="tl__value tnum" :class="`is-${head.level}`">{{ head.value }}<small>{{ head.unit }}</small></p>
            <p v-if="head.sub" class="tl__sub tnum" :title="head.sub">{{ head.sub }}</p>
            <ul v-if="names.length" class="tl__legend">
              <li v-for="(s, k) in names" :key="s.name"><i :style="{ background: swatch(lane, k) }" />{{ s.name }}</li>
              <li v-if="lane.series.length > names.length">{{ t('charts.timeline.more', { n: lane.series.length - names.length }) }}</li>
            </ul>
          </template>
        </div>
        <LaneChart :lane="lane" :count="count" :incident="zone" :height="names.length ? 98 : 84" />
      </div>
      <!-- The section goes on along the same time axis -->
      <slot :name="`after-${g.key}`" />
    </section>

    <div v-if="$slots.default" class="tl__note"><slot /></div>

    <div class="tl__row tl__axis" aria-hidden="true">
      <span />
      <div ref="axis" class="tl__times tnum">
        <span v-for="x in ticks" :key="x.ms" :class="{ 'is-dim': cursor && Math.abs(cursor.x - x.x) < 54 }" :style="{ left: `${x.x}px` }">{{ x.text }}</span>
        <b v-if="cursor" :style="{ left: `${Math.min(width - 24, Math.max(24, cursor.x))}px` }">{{ cursor.text }}</b>
      </div>
    </div>
  </section>
</template>

<style scoped>
.tl {
  --scale: 58px;
  --gap: 16px; /* air between lanes */
  container-type: inline-size;
  min-width: 0;
  padding: 16px 8px 6px 20px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.tl__row {
  display: grid;
  grid-template-columns: 208px minmax(0, 1fr);
}

/* ——— State ——— */
.tl__states {
  display: grid;
  gap: 7px;
  margin-bottom: 18px;
}

.tl__states .tl__row {
  grid-template-columns: 208px minmax(0, 1fr) var(--scale);
  align-items: center;
}

.tl__state {
  min-width: 0;
  overflow: hidden;
  font-size: 12.5px;
  line-height: 16px;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

.tl__state a:hover {
  color: var(--color-ink-black);
}

.tl__strip {
  display: flex;
  gap: 2px;
  height: 8px;
}

.tl__strip i {
  flex: 1 1 0;
  min-width: 4px;
  border-radius: 2px;
  background: var(--neutral);
}

.tl__strip .is-ok {
  background: var(--status-ok);
}

.tl__strip .is-warn {
  background: var(--status-warn);
}

.tl__strip .is-crit {
  background: var(--status-crit);
}

.tl__more {
  padding-left: 8px;
  font-size: 11.5px;
  text-align: left;
  color: var(--color-slate-gray);
}

/* ——— Group ——— */
.tl__group {
  scroll-margin-top: 120px;
}

.tl__head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 14px;
  margin-right: 12px;
  padding: 4px 0 12px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.tl__head h2 {
  font-size: 15px;
  font-weight: 500;
  color: var(--color-ink-black);
}

.tl__group + .tl__group {
  margin-top: 34px;
}

/* Without a heading this continues the previous group */
.tl__group + .tl__group:not([data-sec]) {
  margin-top: var(--gap);
}

.tl__note {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 16px;
  padding: 18px 12px 22px 0;
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.tl__prev {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  margin-left: auto;
}

.tl__prev i {
  width: 18px;
  border-top: 2px dotted var(--color-slate-gray);
}

.tl__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 11px;
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.tl__legend li,
.tl__pair span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.tl__legend i,
.tl__pair i {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 2px;
}

/* ——— Lane ——— */
.tl__lane + .tl__lane {
  margin-top: var(--gap);
}

.tl__info {
  display: flex;
  flex-direction: column;
  justify-content: center;
  min-width: 0;
  padding-right: 16px;
}

.tl__info h3 {
  font-size: 12.5px;
  font-weight: 400;
  line-height: 1.3;
  color: var(--color-slate-gray);
}

.tl__value {
  font-size: 21px;
  font-weight: 500;
  letter-spacing: -0.4px;
  line-height: 1.3;
  white-space: nowrap;
}

.tl__value small {
  margin-left: 4px;
  font-size: 12px;
  font-weight: 400;
  letter-spacing: 0;
  color: var(--color-slate-gray);
}

.tl__value.is-warn {
  color: var(--warn-mid);
}

.tl__value.is-crit {
  color: var(--status-crit);
}

.tl__sub {
  overflow: hidden;
  font-size: 11.5px;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

.tl__info .tl__legend {
  margin-top: 3px;
}

.tl__pair {
  position: relative;
  display: grid;
  gap: 1px;
  margin-top: 3px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.tl__pair b {
  margin-left: auto;
  font-size: 15px;
  font-weight: 500;
  letter-spacing: -0.2px;
  color: var(--color-ink-black);
}

.tl__pair small {
  position: absolute;
  top: -20px;
  right: 0;
  font-size: 11.5px;
}

/* ——— Axis: on a long service it sticks to the bottom of the screen so the time under the cursor stays visible ——— */
.tl__axis {
  position: sticky;
  bottom: 0;
  z-index: 2;
  margin-top: 6px;
  padding-bottom: 6px;
  background: var(--surface-card-mist);
}

.tl__times {
  position: relative;
  height: 24px;
  margin-right: var(--scale);
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.tl__times > * {
  position: absolute;
  top: 6px;
  transform: translateX(-50%);
  line-height: 18px;
  white-space: nowrap;
}

.tl__times .is-dim {
  opacity: 0;
}

.tl__times b {
  padding: 0 8px;
  border-radius: 9999px;
  font-weight: 500;
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

/* Narrow: the label is above the chart, not to the left */
@container (max-width: 680px) {
  .tl__group {
    --gap: 24px;
  }

  .tl__row,
  .tl__states .tl__row {
    grid-template-columns: minmax(0, 1fr);
  }

  .tl__states .tl__row {
    gap: 5px;
  }

  .tl__strip {
    margin-right: var(--scale);
  }

  .tl__info {
    padding: 0 12px 8px 0;
  }

  .tl__pair small {
    position: static;
  }

  .tl__pair {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 14px;
  }

  .tl__pair b {
    margin-left: 2px;
  }

  .tl__axis > span {
    display: none;
  }
}
</style>
