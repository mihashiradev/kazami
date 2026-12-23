<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { Bell, Bookmark, ChartSpline, LayoutDashboard } from 'lucide-vue-next'
import { useSavedQueries, useLogTargets } from '@backend/logResults'
import WidgetPin from '@/components/dashboards/WidgetPin.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useAction } from '@/composables/useAction'
import { uid } from '@/lib/dashboards/look'
import { freshWidget } from '@/lib/dashboards/widgets'
import { singleProblem } from '@/lib/logCount'
import { parseSteps, splitSteps, stepsText } from '@/lib/logSteps'
import { t } from '@/i18n'

// What to do with a query on the logs page: save it, put it on a dashboard, watch it
// with an alert or count it as a metric. The last three are only for a count.
const props = defineProps({
  choice: { type: Object, required: true }, // { query, level, type, project, host, name }
  view: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
})
const emit = defineEmits(['alert', 'metric'])

const open = ref(false)
const part = ref('')
const saved = useSavedQueries()
const may = useLogTargets()
const { busy, error, fields, clear, run } = useAction()
const done = ref('') // the dashboard the widget was added to

const count = computed(() => parseSteps(splitSteps(props.choice.query ?? '').steps ?? ''))
const single = computed(() => {
  if (!count.value) return ''
  // An alert and a metric need no time step, order or number of groups: we just do not take them
  return splitSteps(props.choice.query).search + ` | ${stepsText({ ...count.value, every: '', sort: '', asc: false, limit: 0 })}`
})
const why = computed(() => {
  if (!count.value) return t('logs.save.onlyCount')
  if ((props.choice.project?.length ?? 0) > 1) return t('logs.save.oneProject')
  return singleProblem(single.value)
})

const form = reactive({ name: '', where: 'me' })
const places = computed(() => [
  { value: 'me', label: t('logs.save.forMe') },
  ...(saved.everyone.value ? [{ value: 'all', label: t('logs.save.forAll') }] : []),
  ...saved.projects.value.map((p) => ({ value: `p:${p.value}`, label: t('logs.save.forProject', { name: p.label }) })),
])
const placeOf = (q) => (q.personal ? 'me' : q.project ? `p:${q.project}` : 'all')
const same = computed(() => saved.list.value.find((q) => q.canEdit && q.name === form.name.trim() && placeOf(q) === form.where))
watch(open, (v) => {
  if (!v) return
  part.value = ''
  done.value = ''
  clear()
})
watch(form, clear)

async function save() {
  const ok = await run(() =>
    saved.save({
      id: same.value?.id, name: form.name.trim(), personal: form.where === 'me', project: form.where.startsWith('p:') ? form.where.slice(2) : null,
      choice: props.choice, view: count.value ? props.view : '',
    }))
  if (!ok) return
  form.name = ''
  open.value = false
}
const VIEWS = { number: 'stat', table: 'table', bars: 'bargauge' }
const widget = computed(() => {
  const type = count.value?.every ? 'timeseries' : (VIEWS[props.view] ?? (count.value?.by.length ? 'bargauge' : 'stat'))
  const w = freshWidget(type, uid())
  return { ...w, title: '', data: { mode: 'count', count: { ...props.choice } } }
})
function hand(what) {
  open.value = false
  emit(what, { ...props.choice, query: single.value.trim() })
}
</script>

<template>
  <UiPopover v-model:open="open" :width="300" align="end" class="lsave">
    <template #trigger="{ toggle }">
      <UiButton variant="ghost" size="sm" type="button" :disabled="disabled" :aria-expanded="open" aria-haspopup="dialog" @click="toggle"><Bookmark />{{ t('common.save') }}</UiButton>
    </template>

    <form v-if="part === 'query'" class="lsave__form" @submit.prevent="save">
      <label class="k-field">
        <span>{{ t('logs.save.name') }}</span>
        <input v-model="form.name" class="k-input" maxlength="120" :placeholder="t('logs.save.namePlaceholder')" autofocus />
      </label>
      <label class="k-field">
        <span>{{ t('logs.save.where') }}</span>
        <UiSelect v-model="form.where" :options="places" />
      </label>
      <p v-if="error" class="lsave__error" role="alert">{{ fields.name ?? error }}</p>
      <UiButton variant="primary" size="sm" type="submit" :disabled="!form.name.trim() || busy">{{ same ? t('logs.save.replace') : t('common.save') }}</UiButton>
    </form>

    <template v-else-if="part === 'widget'">
      <p v-if="done" class="lsave__done">{{ t('ai.chart.pinned') }} <RouterLink :to="`/dashboards/${done}`">{{ t('logs.save.openDashboard') }}</RouterLink></p>
      <WidgetPin v-else :widget="widget" @done="done = $event" />
    </template>

    <ul v-else class="lsave__menu">
      <li><button type="button" @click="part = 'query'"><Bookmark :size="15" /><span>{{ t('logs.save.query') }}<small>{{ t('logs.save.queryHint') }}</small></span></button></li>
      <li v-if="may.widget.value"><button type="button" :disabled="!count" @click="part = 'widget'"><LayoutDashboard :size="15" /><span>{{ t('logs.save.widget') }}<small>{{ count ? t('logs.save.widgetHint') : t('logs.save.onlyCount') }}</small></span></button></li>
      <li v-if="may.alert.value"><button type="button" :disabled="!!why" @click="hand('alert')"><Bell :size="15" /><span>{{ t('logs.save.alert') }}<small>{{ why || t('logs.save.alertHint') }}</small></span></button></li>
      <li v-if="may.metric.value"><button type="button" :disabled="!!why" @click="hand('metric')"><ChartSpline :size="15" /><span>{{ t('logs.save.metric') }}<small>{{ why || t('logs.save.metricHint') }}</small></span></button></li>
    </ul>
  </UiPopover>
</template>

<style scoped>
/* On a phone the button is not at the edge: the menu is wider than the space to its left, so the whole row measures it */
@media (max-width: 899.98px) {
  .lsave {
    position: static;
  }
}

.lsave__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 10px;
}

.lsave__error {
  font-size: 12.5px;
  color: var(--status-crit);
}

.lsave__done {
  padding: 10px;
  font-size: 13px;
}

.lsave__done a {
  color: var(--blue-accent);
}

.lsave__menu {
  margin: 0;
  padding: 0;
  list-style: none;
}

.lsave__menu button {
  display: flex;
  gap: 10px;
  width: 100%;
  padding: 9px 10px;
  border-radius: 10px;
  font-size: 13px;
  text-align: left;
}

.lsave__menu button:hover:not(:disabled) {
  background: var(--hover-bg);
}

.lsave__menu button:disabled {
  cursor: default;
  color: var(--color-ash-gray);
}

.lsave__menu svg {
  flex: none;
  margin-top: 1px;
}

.lsave__menu small {
  display: block;
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.35;
  color: var(--color-ash-gray);
}
</style>
