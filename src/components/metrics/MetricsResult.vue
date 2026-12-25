<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ArrowDown, ArrowUp } from 'lucide-vue-next'
import TimeChart from '@/components/charts/TimeChart.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { provideCrosshair } from '@/composables/useCrosshair'
import { useElementSize } from '@/composables/useElementSize'
import { peakOf } from '@/lib/chart'
import { formatValue, labelString } from '@/lib/promql/format'
import { mean, num } from '@/lib/format'
import { t } from '@/i18n'
import { axisLabels, stamp } from '@/lib/time'

// Query result: a common chart and a table legend (value at the cursor point,
// average, maximum) or a table of current values. A click on a legend row
// hides the series, Alt+click leaves only it.
const props = defineProps({
  rows: { type: Array, required: true }, // [{ id, letter?, name, labels, title?, values, format }]
  times: { type: Array, required: true },
  stepMs: { type: Number, required: true },
  narrow: { type: String, default: 'topk(10, …)' }, // what to reduce the number of series with
})

const PALETTE = ['var(--series-1)', 'var(--series-2)', 'var(--series-3)', 'var(--chart-violet)', 'var(--chart-gold)', 'var(--chart-teal)', 'var(--chart-rose)', 'var(--chart-olive)', 'var(--series-5)', 'var(--chart-sky)']
const MAX_SERIES = 20
const MAX_ROWS = 200

const fullName = (r) => r.title ?? labelString(r.labels)
const hover = provideCrosshair()
const view = ref('chart')
const hidden = reactive(new Set())
const sortDesc = ref(true)

watch(
  () => props.rows.map((r) => r.id).join('|'),
  () => hidden.clear(),
)

const colored = computed(() => props.rows.map((r, k) => ({ ...r, color: PALETTE[k % PALETTE.length] })))
const shown = computed(() => colored.value.filter((r) => !hidden.has(r.id)).slice(0, MAX_SERIES))

const axis = computed(() => axisLabels(props.times))

// All series are in their query's units; if the unit is the same for all, we label the scale
const common = computed(() => {
  const fs = [...new Set(shown.value.map((r) => `${r.format.suffix}|${r.format.scale}`))]
  return fs.length === 1 ? shown.value[0]?.format : null
})
// Percentages up to 100: the scale is exactly up to 100 %, not a "nice" 200
const percentMax = computed(() => {
  if (common.value?.suffix !== '%') return null
  const peak = peakOf(shown.value.map((r) => r.values))
  return peak <= 100 ? 100 : null
})
const chartSeries = computed(() =>
  shown.value.map((r) => ({ name: r.name, values: r.values.map((v) => (v == null ? null : v / r.format.scale)) })),
)

const legend = computed(() =>
  colored.value.map((r) => {
    const vals = r.values.filter((v) => v != null)
    const at = hover.value == null ? r.values.findLast((v) => v != null) : r.values[hover.value]
    return {
      ...r,
      now: formatValue(at, r.format),
      avg: formatValue(mean(r.values), r.format),
      max: formatValue(vals.length ? Math.max(...vals) : null, r.format),
      last: vals.at(-1) ?? null,
    }
  }),
)

const table = computed(() =>
  [...legend.value].sort((a, b) => (sortDesc.value ? 1 : -1) * ((b.last ?? -Infinity) - (a.last ?? -Infinity))),
)

function toggle(r, e) {
  if (e.altKey) {
    const onlyThis = hidden.size === props.rows.length - 1 && !hidden.has(r.id)
    hidden.clear()
    if (!onlyThis) for (const x of props.rows) if (x.id !== r.id) hidden.add(x.id)
    return
  }
  hidden.has(r.id) ? hidden.delete(r.id) : hidden.add(r.id)
}

const when = computed(() => (hover.value == null ? t('metrics.result.now') : stamp(props.times[hover.value])))
const stepLabel = computed(() => {
  const s = props.stepMs / 1000
  return s < 60 ? t('metrics.result.sec', { n: Math.round(s) }) : s < 3600 ? t('format.min', { n: Math.round(s / 60) }) : t('format.h', { n: num(s / 3600, 1) })
})
const overflow = computed(() => Math.max(0, colored.value.filter((r) => !hidden.has(r.id)).length - MAX_SERIES))

// The chart takes all the space given: next to a long list of metrics it is taller
const X_AXIS = 26
const plot = ref(null)
const { height: room } = useElementSize(plot)
const height = computed(() => Math.max(260, Math.floor(room.value) - X_AXIS))
</script>

<template>
  <section class="mres">
    <header class="mres__head">
      <strong class="tnum">{{ t('metrics.seriesCount', rows.length) }}</strong>
      <span class="tnum">{{ t('metrics.result.step', { step: stepLabel }) }}</span>
      <span v-if="common?.suffix" class="mres__unit">{{ common.suffix }}</span>
      <UiSegmented
        v-model="view"
        class="mres__view"
        :options="[
          { value: 'chart', label: t('metrics.result.chart') },
          { value: 'table', label: t('metrics.result.table') },
        ]"
        size="sm"
        :label="t('metrics.result.view')"
      />
    </header>

    <template v-if="view === 'chart'">
      <div v-if="shown.length" ref="plot" class="mres__plot">
        <TimeChart
          :series="chartSeries"
          :labels="axis"
          :unit="common?.suffix === '%' ? '%' : ''"
          :decimals="common?.decimals ?? 2"
          :colors="shown.map((r) => r.color)"
          :max="percentMax"
          :height="height"
        />
      </div>
      <p v-else class="mres__empty">{{ t('metrics.result.allHidden') }}</p>
      <p v-if="overflow" class="mres__note">
        {{ t('metrics.result.overflow', { max: MAX_SERIES, n: overflow }) }}
        <code>{{ narrow }}</code>.
      </p>

      <table class="mres__legend">
        <thead>
          <tr>
            <th>{{ t('metrics.result.series') }}</th>
            <th class="is-num">{{ when }}</th>
            <th class="is-num is-extra">{{ t('metrics.result.avg') }}</th>
            <th class="is-num is-extra">{{ t('metrics.result.max') }}</th>
            <th v-if="$slots.end" class="is-end" />
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="r in legend.slice(0, MAX_ROWS)"
            :key="r.id"
            :class="{ 'is-off': hidden.has(r.id) }"
            :title="`${fullName(r)}\n${t('metrics.result.rowHint')}`"
            @click="toggle(r, $event)"
          >
            <td>
              <span class="mres__name">
                <i :style="{ background: r.color }" />
                <b v-if="r.letter" class="mres__letter">{{ r.letter }}</b>
                <span>{{ r.name }}</span>
              </span>
            </td>
            <td class="is-num tnum is-now">{{ r.now }}</td>
            <td class="is-num tnum is-extra">{{ r.avg }}</td>
            <td class="is-num tnum is-extra">{{ r.max }}</td>
            <td v-if="$slots.end" class="is-end"><slot name="end" :row="r" /></td>
          </tr>
        </tbody>
      </table>
    </template>

    <table v-else class="mres__table">
      <thead>
        <tr>
          <th>{{ t('metrics.result.series') }}</th>
          <th class="is-num">
            <button type="button" class="mres__sort" @click="sortDesc = !sortDesc">
              {{ t('metrics.result.valueNow') }}
              <ArrowDown v-if="sortDesc" :size="12" />
              <ArrowUp v-else :size="12" />
            </button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="r in table.slice(0, MAX_ROWS)" :key="r.id">
          <td>
            <span class="mres__name">
              <b v-if="r.letter" class="mres__letter">{{ r.letter }}</b>
              <code class="mres__labels">{{ fullName(r) }}</code>
            </span>
          </td>
          <td class="is-num tnum">{{ formatValue(r.last, r.format) }}</td>
        </tr>
      </tbody>
    </table>
    <p v-if="rows.length > MAX_ROWS" class="mres__note">{{ t('metrics.result.moreRows', { max: MAX_ROWS, n: rows.length }) }}</p>
  </section>
</template>

<style scoped>
.mres {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px 18px 12px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.mres__plot {
  position: relative;
  flex: 1 0 286px;
}

.mres__plot > * {
  position: absolute;
  inset: 0;
}

.mres__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
  font-size: 13px;
}

.mres__head strong {
  font-weight: 500;
}

.mres__head span {
  color: var(--color-slate-gray);
}

.mres__unit {
  padding: 1px 8px;
  border-radius: 9999px;
  font-size: 12px;
  background: var(--color-paper-white);
}

.mres__view {
  margin-left: auto;
}

.mres__empty,
.mres__note {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.mres__note code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.mres__legend,
.mres__table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12.5px;
}

.mres__legend th,
.mres__table th {
  padding-bottom: 4px;
  font-size: 11.5px;
  font-weight: 400;
  text-align: left;
  color: var(--color-ash-gray);
}

.mres__legend td,
.mres__table td {
  height: 28px;
  border-top: 1px solid var(--line);
  white-space: nowrap;
}

.mres__legend tbody tr {
  cursor: pointer;
  transition: opacity 0.15s;
}

.mres__legend tbody tr:hover td {
  background: rgb(var(--lift) / 0.6);
}

.mres__legend tbody tr.is-off {
  opacity: 0.4;
}

.is-num {
  width: 96px;
  padding-left: 12px;
  text-align: right !important;
}

.is-end {
  width: 32px;
  text-align: right !important;
}

.is-now {
  font-weight: 500;
}

.mres__name {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  max-width: min(640px, 60cqw);
}

.mres__name > span,
.mres__labels {
  overflow: hidden;
  text-overflow: ellipsis;
}

.mres__name i {
  flex: none;
  width: 10px;
  height: 3px;
  border-radius: 2px;
}

.mres__letter {
  flex: none;
  display: inline-grid;
  place-items: center;
  width: 16px;
  height: 16px;
  border-radius: 4px;
  font-size: 10px;
  font-weight: 500;
  color: var(--color-slate-gray);
  background: var(--color-paper-white);
}

.mres__labels {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.mres__sort {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: inherit;
}

.mres__sort:hover {
  color: var(--color-ink-black);
}

@container (max-width: 520px) {
  .is-extra {
    display: none;
  }
}
</style>
