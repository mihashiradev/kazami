<script setup>
import { computed, ref, useId, watch } from 'vue'
import { Plus, X } from 'lucide-vue-next'
import { useMetrics } from '@backend/metrics'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useLabels } from '@/composables/useLabels'
import { GROUPINGS, RANGE_FUNCTIONS, WINDOWS, emptyShape, shapeOf, shapeText, usualFn } from '@/lib/promql/build'
import { t, te } from '@/i18n'

// Metric query builder: metric, conditions, function, grouping. Fields and text are one and the same:
// editing a field rewrites the text, and text that does not fit here stays text.
const expr = defineModel({ type: String, required: true })
const emit = defineEmits(['run'])
const { catalog } = useMetrics()
const labels = useLabels()
const uid = useId()

const OPS = ['=', '!=', '=~', '!~']
// An unfinished condition (without a value) does not get into the text, so it lives here
const pending = ref(null)
const shape = computed(() => shapeOf(expr.value))
watch(() => shape.value?.metric, () => (pending.value = null))
watch(() => shape.value?.metric, (name) => name && labels.loadNames(name), { immediate: true })
watch(() => [shape.value?.metric, ...(shape.value?.filters ?? []), pending.value].map((f) => f?.label ?? f).join('\n'), () => {
  const { metric, filters } = shape.value ?? {}
  if (metric) for (const f of [...filters, pending.value]) if (f?.label) labels.loadValues(metric, f.label)
}, { immediate: true })

function change(patch) {
  expr.value = shapeText({ ...shape.value, ...patch })
  emit('run')
}
function setMetric(name) {
  if (!name || name === shape.value.metric) return
  const known = catalog.value.find((m) => m.name === name)
  expr.value = shapeText({ ...emptyShape(name), fn: usualFn(known?.type) })
  emit('run')
}
const names = computed(() => labels.names(shape.value.metric))
const withCurrent = (list, value) => (value && !list.includes(value) ? [value, ...list] : list)
const labelOptions = (current) => withCurrent(names.value, current)

const setFilter = (i, patch) => change({ filters: shape.value.filters.map((f, k) => (k === i ? { ...f, ...patch } : f)) })
const dropFilter = (i) => change({ filters: shape.value.filters.filter((_, k) => k !== i) })
function finish(value) {
  if (!value) return
  change({ filters: [...shape.value.filters, { ...pending.value, value }] })
  pending.value = null
}

const fnOptions = computed(() => [{ value: '', label: t('metrics.build.none') }, ...RANGE_FUNCTIONS.map((f) => ({ value: f, label: te(`metrics.build.fns.${f}`) ? `${t(`metrics.build.fns.${f}`)} · ${f}` : f }))])
const aggOptions = [{ value: '', label: t('metrics.build.noAgg') }, ...GROUPINGS.map((a) => ({ value: a, label: `${t(`metrics.build.aggs.${a}`)} · ${a}` }))]
const byOptions = (current) => [
  { value: '', label: current ? t('metrics.build.remove') : t('metrics.build.addBy') },
  ...labelOptions(current).filter((l) => l === current || !shape.value.by.includes(l)).map((l) => ({ value: l, label: l })),
]
function setBy(i, label) {
  const by = [...shape.value.by]
  label ? (by[i] = label) : by.splice(i, 1)
  change({ by })
}
const ranked = computed(() => shape.value.agg.endsWith('k'))
</script>

<template>
  <div class="qb" role="group" :aria-label="t('metrics.build.toggle')">
    <p v-if="!shape" class="qb__note">{{ t('metrics.build.tooComplex') }}</p>
    <template v-else>
      <label class="qb__part">
        <span>{{ t('metrics.build.metric') }}</span>
        <input class="k-input is-mono qb__metric" :value="shape.metric" :list="`${uid}-m`" spellcheck="false" autocomplete="off" @change="setMetric($event.target.value.trim())" />
        <datalist :id="`${uid}-m`"><option v-for="m in catalog" :key="m.name" :value="m.name">{{ m.help }}</option></datalist>
      </label>

      <template v-if="shape.metric">
        <div class="qb__part">
          <span>{{ t('metrics.build.filters') }}</span>
          <span v-for="(f, i) in shape.filters" :key="i" class="qb__filter">
            <UiSelect :model-value="f.label" :options="labelOptions(f.label)" size="sm" @update:model-value="setFilter(i, { label: $event, value: '' })" />
            <UiSelect :model-value="f.op" :options="OPS" size="sm" class="qb__op" @update:model-value="setFilter(i, { op: $event })" />
            <input class="k-input is-mono" :value="f.value" :list="`${uid}-${i}`" :placeholder="t('metrics.build.value')" spellcheck="false" autocomplete="off" @change="setFilter(i, { value: $event.target.value })" />
            <datalist :id="`${uid}-${i}`"><option v-for="v in labels.values(shape.metric, f.label)" :key="v" :value="v" /></datalist>
            <button type="button" class="qb__x" :aria-label="t('metrics.build.remove')" @click="dropFilter(i)"><X :size="13" /></button>
          </span>
          <span v-if="pending" class="qb__filter">
            <UiSelect v-model="pending.label" :options="labelOptions(pending.label)" size="sm" />
            <UiSelect v-model="pending.op" :options="OPS" size="sm" class="qb__op" />
            <input class="k-input is-mono" :list="`${uid}-new`" :placeholder="t('metrics.build.value')" spellcheck="false" autocomplete="off" @change="finish($event.target.value)" />
            <datalist :id="`${uid}-new`"><option v-for="v in labels.values(shape.metric, pending.label)" :key="v" :value="v" /></datalist>
            <button type="button" class="qb__x" :aria-label="t('metrics.build.remove')" @click="pending = null"><X :size="13" /></button>
          </span>
          <button v-else-if="names.length" type="button" class="qb__add" @click="pending = { label: names[0], op: '=' }"><Plus :size="13" />{{ t('metrics.build.addFilter') }}</button>
        </div>

        <div class="qb__part">
          <span>{{ t('metrics.build.fn') }}</span>
          <UiSelect :model-value="shape.fn" :options="fnOptions" size="sm" @update:model-value="change({ fn: $event })" />
          <template v-if="shape.fn">
            <span>{{ t('metrics.build.window') }}</span>
            <UiSelect :model-value="shape.window" :options="withCurrent(WINDOWS, shape.window)" size="sm" @update:model-value="change({ window: $event })" />
          </template>
        </div>

        <div class="qb__part">
          <span>{{ t('metrics.build.agg') }}</span>
          <UiSelect :model-value="shape.agg" :options="aggOptions" size="sm" @update:model-value="change({ agg: $event, by: $event.endsWith('k') || !$event ? [] : shape.by })" />
          <template v-if="ranked">
            <input class="k-input qb__top" type="number" min="1" max="100" :value="shape.top" :aria-label="t('metrics.build.top')" @change="change({ top: Math.max(1, Math.round(Number($event.target.value)) || 5) })" />
          </template>
          <template v-else-if="shape.agg">
            <span>{{ t('metrics.build.by') }}</span>
            <UiSelect v-for="(l, i) in shape.by" :key="l" :model-value="l" :options="byOptions(l)" size="sm" @update:model-value="setBy(i, $event)" />
            <UiSelect :key="`+${shape.by.length}`" model-value="" :options="byOptions('')" size="sm" class="is-more" @update:model-value="setBy(shape.by.length, $event)" />
          </template>
        </div>
      </template>
    </template>
  </div>
</template>

<style scoped>
.qb {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 18px;
  margin: 8px 0 4px 32px;
}

.qb__part {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-width: 0;
  max-width: 100%;
}

.qb__part > span:not(.qb__filter) {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.qb .k-input {
  width: 150px;
  height: 30px;
  padding: 0 10px;
  font-size: 12.5px;
}

.qb .qb__metric {
  width: 280px;
  max-width: 100%;
}

.qb .qb__top {
  width: 64px;
}

.qb :deep(select) {
  max-width: 230px;
  field-sizing: content;
  text-overflow: ellipsis;
}

.qb__filter {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
}

.qb__op :deep(select) {
  min-width: 52px;
  padding: 0 22px 0 10px;
}

.qb__x {
  display: grid;
  place-items: center;
  width: 24px;
  height: 30px;
  border-radius: 8px;
  color: var(--color-ash-gray);
}

.qb__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.qb__add {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 30px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.qb__add:hover {
  color: var(--color-ink-black);
}

.is-more :deep(select) {
  color: var(--color-slate-gray);
  background: none;
}

.qb__note {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

@media (max-width: 639.98px) {
  .qb {
    margin-left: 0;
  }
}
</style>
