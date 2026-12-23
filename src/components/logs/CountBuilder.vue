<script setup>
import { computed, ref } from 'vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { fieldLabel as usualLabel } from '@/lib/logCount'
import { FUNCTIONS, USUAL, callText } from '@/lib/logSteps'
import { t, te } from '@/i18n'

// Count builder: "Show … · Break down by … · Period …". These are the same steps as in the text
// of the query after |, so an edit here changes the text, and editing the text changes the fields.
const props = defineProps({
  steps: { type: Object, default: null }, // parseSteps(); null means the text still has an error
  fields: { type: Array, required: true }, // [{ name, number, example }]: what the lines contain
  single: { type: Boolean, default: false }, // one number per group: for an alert and a metric
  overTime: { type: Boolean, default: true },
})
const emit = defineEmits(['change'])

const MAX_CALLS = 5
const MAX_BY = 4
const EVERY = ['1m', '5m', '15m', '1h', '1d']
const LIMITS = [5, 10, 20, 50, 100]

const refused = ref(0) // how many times a choice was rejected: the list has to be returned to the previous value
const problem = ref('')
function change(patch) {
  problem.value = ''
  const next = { ...props.steps, ...patch }
  // An order by something no longer in the result is not needed
  if (next.sort && !next.by.includes(next.sort) && !next.calls.some((c) => callText(c) === next.sort)) Object.assign(next, { sort: '', asc: false })
  emit('change', next)
}
function refuse(text) {
  problem.value = text
  refused.value++
}

const withCurrent = (list, value) => (value && !list.includes(value) ? [...list, value] : list)
const found = computed(() => props.fields.map((f) => f.name))
// An average is more often computed over durations and sizes, and almost never over codes and numbers
const rank = (f) => (/\d[a-zµ]+$/i.test(f.example ?? '') || /ms$|sec|duration|time|took|latency|elapsed|size|bytes/i.test(f.name) ? 0 : /(status|code|port|pid|id)$/i.test(f.name) ? 2 : 1)
const numbers = computed(() => props.fields.filter((f) => f.number).sort((x, y) => rank(x) - rank(y)).map((f) => f.name))

// ——— Show ———
const needsNumber = (fn) => fn !== 'count' && fn !== 'uniq'
const fnLabel = (fn) => (te(`logs.count.fn.${fn}`) ? t(`logs.count.fn.${fn}`) : fn)
const fnOptions = (current) => withCurrent(FUNCTIONS, current).map((fn) => ({ value: fn, label: fnLabel(fn) }))
const moreFns = computed(() => [{ value: '', label: t('logs.count.addFn') }, ...fnOptions()])
const callOptions = (i) => [...fnOptions(props.steps.calls[i].fn), ...(props.steps.calls.length > 1 ? [{ value: '', label: t('logs.count.remove') }] : [])]
const fieldOptions = (c) =>
  needsNumber(c.fn)
    ? withCurrent(numbers.value, c.field)
    : [...(c.fn === 'count' ? [{ value: '', label: t('logs.count.anyLine') }] : []), ...withCurrent([...USUAL, ...found.value], c.field).map((f) => ({ value: f, label: usualLabel(f) }))]

function setFn(i, fn) {
  const { calls } = props.steps
  if (!fn) return change({ calls: calls.filter((_, k) => k !== i) })
  let field = calls[i]?.field ?? ''
  if (fn === 'count' && i === calls.length) field = ''
  if (needsNumber(fn) && (!field || USUAL.includes(field))) field = calls.find((c) => needsNumber(c.fn))?.field ?? numbers.value[0] ?? ''
  if (fn === 'uniq' && !field) field = found.value[0] ?? 'name'
  if (needsNumber(fn) && !field) return refuse(t('logs.count.noNumbers'))
  setCall(i, { fn, field })
}
function setCall(i, call) {
  if (props.steps.calls.some((c, k) => k !== i && callText(c) === callText(call))) return refuse(t('logs.count.twice'))
  const calls = [...props.steps.calls]
  calls[i] = call
  // The order follows the changed function
  const old = props.steps.calls[i]
  change({ calls, ...(old && props.steps.sort === callText(old) && { sort: callText(call) }) })
}

// ——— Break down by ———
const byOptions = (i) => {
  const { by } = props.steps
  const free = withCurrent([...USUAL, ...found.value], by[i]).filter((f) => f === by[i] || !by.includes(f))
  const none = by[i] ? t('logs.count.remove') : by.length ? t('logs.count.addBy') : t('logs.count.noBy')
  return [{ value: '', label: none }, ...free.map((f) => ({ value: f, label: usualLabel(f) }))]
}
function setBy(i, field) {
  const by = [...props.steps.by]
  field ? (by[i] = field) : by.splice(i, 1)
  change({ by })
}

// ——— Period and how many groups ———
const everyOptions = computed(() => [
  { value: '', label: t('logs.count.whole') },
  { value: 'auto', label: t('logs.count.auto') },
  ...withCurrent(EVERY, props.steps.every === 'auto' ? '' : props.steps.every).map((e) => ({ value: e, label: t(`logs.count.unit.${e.at(-1)}`, { n: Number(e.slice(0, -1)) }) })),
])
const limitOptions = computed(() => [{ value: 0, label: t('logs.count.limitAuto') }, ...withCurrent(LIMITS, props.steps.limit)])
</script>

<template>
  <div class="cbuild" :aria-label="t('logs.count.builder')" role="group">
    <template v-if="steps">
      <div class="cbuild__part">
        <span>{{ t('logs.count.show') }}</span>
        <span v-for="(c, i) in steps.calls" :key="`${i} ${refused}`" class="cbuild__call">
          <UiSelect :model-value="c.fn" :options="callOptions(i)" size="sm" :aria-label="t('logs.count.show')" @update:model-value="setFn(i, $event)" />
          <UiSelect
            v-if="c.fn !== 'count' || c.field"
            :model-value="c.field"
            :options="fieldOptions(c)"
            size="sm"
            :aria-label="t('logs.count.field')"
            @update:model-value="setCall(i, { fn: c.fn, field: $event })"
          />
        </span>
        <UiSelect v-if="!single && steps.calls.length < MAX_CALLS" :key="`+${steps.calls.length} ${refused}`" class="is-more" model-value="" :options="moreFns" size="sm" @update:model-value="setFn(steps.calls.length, $event)" />
      </div>
      <div class="cbuild__part">
        <span>{{ t('logs.count.by') }}</span>
        <UiSelect v-for="(f, i) in steps.by" :key="f" :model-value="f" :options="byOptions(i)" size="sm" @update:model-value="setBy(i, $event)" />
        <UiSelect v-if="steps.by.length < MAX_BY" :key="`+${steps.by.length}`" :class="{ 'is-more': steps.by.length }" model-value="" :options="byOptions(steps.by.length)" size="sm" @update:model-value="setBy(steps.by.length, $event)" />
      </div>
      <div v-if="overTime" class="cbuild__part">
        <span>{{ t('logs.count.every') }}</span>
        <UiSelect :model-value="steps.every" :options="everyOptions" size="sm" @update:model-value="change({ every: $event })" />
      </div>
      <div v-if="steps.by.length && !single" class="cbuild__part">
        <span>{{ t('logs.count.limit') }}</span>
        <UiSelect :model-value="steps.limit" :options="limitOptions" size="sm" @update:model-value="change({ limit: Number($event) })" />
      </div>
      <p v-if="problem" class="cbuild__note" role="alert">{{ problem }}</p>
    </template>
    <p v-else class="cbuild__note">{{ t('logs.count.textOnly') }}</p>
  </div>
</template>

<style scoped>
.cbuild {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 18px;
  margin-bottom: 12px;
}

.cbuild__part {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.cbuild__part > span:first-child {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.cbuild__call {
  display: inline-flex;
  gap: 2px;
  min-width: 0;
}

.cbuild :deep(select) {
  max-width: 210px;
  field-sizing: content; /* width by the chosen one, not by the longest */
  text-overflow: ellipsis;
}

.is-more :deep(select) {
  color: var(--color-slate-gray);
  background: none;
}

.is-more :deep(select:hover) {
  background: var(--hover-bg);
}

.cbuild__note {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}
</style>
