<script setup>
import { computed, ref, watch } from 'vue'
import { ArrowDown, ArrowUp, List } from 'lucide-vue-next'
import MetricsResult from '@/components/metrics/MetricsResult.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { LEVEL_LABEL, TYPES, nameLabel } from '@/lib/logFields'
import { formatValue, unitFormat } from '@/lib/promql/format'
import { t, te } from '@/i18n'

// The count result: a number, bars, a table or lines over time.
// From a table row and from a bar, to the logs themselves with this condition.
const props = defineProps({
  answer: { type: Object, required: true },
  sort: { type: String, default: '' }, // what it is ordered by: a function or field name
  asc: { type: Boolean, default: false },
  projectName: { type: Function, required: true },
})
const emit = defineEmits(['open', 'sort'])
const view = defineModel('view', { type: String, default: '' })

const overTime = computed(() => props.answer.stepMs > 0)
const views = computed(() => {
  if (overTime.value) return []
  return (props.answer.by.length ? ['bars', 'table'] : ['number', 'table']).map((v) => ({ value: v, label: t(`logs.count.view.${v}`) }))
})
const shown = computed({
  get: () => (views.value.some((v) => v.value === view.value) ? view.value : props.answer.functions.length > 1 && props.answer.by.length ? 'table' : views.value[0]?.value),
  set: (v) => (view.value = v),
})

const formats = computed(() =>
  props.answer.functions.map((f, i) => {
    if (f.fn === 'count' || f.fn === 'uniq') return { scale: 1, suffix: '', decimals: 0 }
    let peak = 0
    let whole = true
    for (const g of props.answer.groups) {
      for (const v of g.values[i]) {
        if (v == null) continue
        peak = Math.max(peak, Math.abs(v))
        whole &&= Number.isInteger(v)
      }
    }
    const format = unitFormat(f.unit, peak)
    return f.unit === 'none' && whole ? { ...format, decimals: 0 } : format
  }),
)

const fieldLabel = (f) => (te(`logs.count.usual.${f}`) ? t(`logs.count.usual.${f}`) : f)
function valueLabel(field, value) {
  if (field === 'project') return props.projectName(value)
  if (value === '') return '—'
  if (field === 'level') return LEVEL_LABEL[value] ?? value
  if (field === 'type') return TYPES.find((x) => x.key === value)?.label ?? value
  return field === 'name' ? nameLabel(value) : value
}
const rows = computed(() =>
  props.answer.groups.map((g) => ({
    by: g.by,
    key: g.by.join('\n'),
    cells: g.by.map((v, i) => valueLabel(props.answer.by[i], v)),
    values: g.values.map((v) => v[0]),
  })),
)

// ——— One function of several: for bars and for lines with different units ———
const column = ref(0)
watch(() => props.answer.functions.length, () => (column.value = 0))
const at = computed(() => Math.min(column.value, props.answer.functions.length - 1))
const peak = computed(() => Math.max(0, ...rows.value.map((r) => Math.abs(r.values[at.value] ?? 0))) || 1)

// ——— Lines over time: the same look as for metrics ———
const together = computed(() => new Set(props.answer.functions.map((f, i) => `${f.unit} ${formats.value[i].scale} ${f.fn === 'count' || f.fn === 'uniq'}`)).size === 1)
const series = computed(() => {
  if (!overTime.value) return []
  const { by, functions, groups } = props.answer
  return groups.flatMap((g) =>
    functions.flatMap((f, i) => {
      if (!together.value && i !== at.value) return []
      const group = g.by.map((v, k) => valueLabel(by[k], v)).join(' · ')
      return {
        id: `${g.by.join('\n')}\n${f.name}`,
        by: g.by,
        name: [group, ((together.value && functions.length > 1) || !group) && f.name].filter(Boolean).join(' · '),
        labels: {},
        title: `${f.name}${by.length ? ` · ${by.map((k, n) => `${fieldLabel(k)}: ${valueLabel(k, g.by[n])}`).join(', ')}` : ''}`,
        values: g.values[i],
        format: formats.value[i],
      }
    }),
  )
})
const sorted = (name, first) => (props.sort ? props.sort === name : first)
</script>

<template>
  <div class="cres">
    <p v-if="!answer.groups.length" class="cres__empty">{{ t('logs.count.nothing') }}</p>

    <template v-else-if="overTime">
      <header v-if="!together" class="cres__head">
        <UiSegmented v-model="column" :options="answer.functions.map((f, i) => ({ value: i, label: f.name }))" size="sm" :label="t('logs.count.show')" />
      </header>
      <MetricsResult :rows="series" :times="answer.times" :step-ms="answer.stepMs" narrow="| limit 10">
        <template v-if="answer.by.length" #end="{ row }">
          <button type="button" class="cres__open" :title="t('logs.count.open')" :aria-label="t('logs.count.open')" @click.stop="emit('open', row.by)"><List :size="14" /></button>
        </template>
      </MetricsResult>
    </template>

    <template v-else>
      <header class="cres__head">
        <span v-if="answer.by.length" class="tnum">{{ t('logs.count.groups', answer.groups.length) }}</span>
        <UiSelect v-if="shown === 'bars' && answer.functions.length > 1" v-model="column" :options="answer.functions.map((f, i) => ({ value: i, label: f.name }))" size="sm" />
        <UiSegmented v-model="shown" :options="views" size="sm" class="cres__views" :label="t('metrics.result.view')" />
      </header>

      <div v-if="shown === 'number'" class="cres__numbers">
        <div v-for="(f, i) in answer.functions" :key="f.name">
          <strong class="tnum">{{ formatValue(rows[0].values[i], formats[i]) }}</strong>
          <span>{{ f.name === 'count' ? t('logs.count.fn.count') : f.name }}</span>
        </div>
      </div>

      <ol v-else-if="shown === 'bars'" class="cres__bars">
        <li v-for="r in rows" :key="r.key">
          <button type="button" :title="t('logs.count.open')" @click="emit('open', r.by)">
            <span class="cres__name">{{ r.cells.join(' · ') }}</span>
            <span class="cres__track"><i :style="{ width: `${(Math.abs(r.values[at] ?? 0) / peak) * 100}%` }" /></span>
            <span class="cres__value tnum">{{ formatValue(r.values[at], formats[at]) }}</span>
          </button>
        </li>
      </ol>

      <div v-else class="cres__scroll">
        <table>
          <thead>
            <tr>
              <th v-for="f in answer.by" :key="f">
                <button type="button" @click="emit('sort', f)">
                  {{ fieldLabel(f) }}<component :is="asc ? ArrowUp : ArrowDown" v-if="sorted(f, false)" :size="12" />
                </button>
              </th>
              <th v-for="(f, i) in answer.functions" :key="f.name" class="is-num">
                <button type="button" @click="emit('sort', f.name)">
                  {{ f.name }}<component :is="asc ? ArrowUp : ArrowDown" v-if="answer.by.length && sorted(f.name, i === 0)" :size="12" />
                </button>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in rows" :key="r.key" :class="{ 'is-link': answer.by.length }" :title="answer.by.length ? t('logs.count.open') : null" @click="answer.by.length && emit('open', r.by)">
              <td v-for="(c, i) in r.cells" :key="i">
                <button v-if="i === 0" type="button" @click.stop="emit('open', r.by)">{{ c }}</button>
                <template v-else>{{ c }}</template>
              </td>
              <td v-for="(v, i) in r.values" :key="`v${i}`" class="is-num tnum">{{ formatValue(v, formats[i]) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
    <p v-if="answer.more" class="cres__note">{{ t('logs.count.more') }}</p>
  </div>
</template>

<style scoped>
.cres {
  container-type: inline-size;
  min-width: 0;
}

.cres__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  padding: 12px 16px 10px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.cres__views {
  margin-left: auto;
}

.cres__empty,
.cres__note {
  padding: 24px 16px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.cres__note {
  padding: 10px 16px 14px;
  font-size: 12px;
}

.cres__numbers {
  display: flex;
  flex-wrap: wrap;
  gap: 20px 48px;
  padding: 12px 16px 28px;
}

.cres__numbers strong {
  display: block;
  font-size: 40px;
  font-weight: 500;
  line-height: 1.15;
  letter-spacing: -1px;
}

.cres__numbers span {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.cres__bars {
  margin: 0;
  padding: 0 8px 10px;
  list-style: none;
}

.cres__bars button {
  display: grid;
  grid-template-columns: minmax(0, 260px) minmax(60px, 1fr) minmax(64px, auto);
  align-items: center;
  gap: 12px;
  width: 100%;
  min-height: 30px;
  padding: 3px 8px;
  border-radius: 8px;
  font-size: 12.5px;
  text-align: left;
}

.cres__bars button:hover {
  background: rgb(var(--lift) / 0.6);
}

.cres__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cres__track i {
  display: block;
  min-width: 2px;
  height: 12px;
  border-radius: 3px;
  background: var(--series-1);
}

.cres__value {
  text-align: right;
}

.cres__scroll {
  overflow-x: auto;
  padding: 0 16px 10px;
}

.cres table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12.5px;
}

.cres th {
  padding: 0 16px 6px 0;
  font-size: 11.5px;
  font-weight: 400;
  text-align: left;
  white-space: nowrap;
  color: var(--color-ash-gray);
}

.cres th button {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: inherit;
}

.cres th button:hover {
  color: var(--color-ink-black);
}

.cres td {
  max-width: 420px;
  height: 30px;
  padding: 0 16px 0 0;
  overflow: hidden;
  border-top: 1px solid var(--line);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cres td button {
  max-width: 100%;
  overflow: hidden;
  text-align: left;
  text-overflow: ellipsis;
}

.cres .is-num {
  padding-right: 0;
  padding-left: 16px;
  text-align: right;
}

.is-link {
  cursor: pointer;
}

.is-link:hover td {
  background: rgb(var(--lift) / 0.6);
}

.cres__open {
  display: inline-grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  vertical-align: middle;
  color: var(--color-ash-gray);
}

.cres__open:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

@container (max-width: 520px) {
  .cres__bars button {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 2px 12px;
    padding-block: 6px;
  }

  .cres__track {
    grid-column: 1 / -1;
    grid-row: 2;
  }
}
</style>
