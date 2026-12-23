<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import { useLogMetrics } from '@backend/logResults'
import CountEditor from './CountEditor.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useAction } from '@/composables/useAction'
import { LISTS, labelNames, singleProblem } from '@/lib/logCount'
import { isCounter, metricLink, metricName } from '@/lib/logMetric'
import { parseSteps, splitSteps } from '@/lib/logSteps'
import { t } from '@/i18n'

// Metric from logs: the hub counts new lines and writes the numbers to the project's metrics
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  choice: { type: Object, default: null },
  unit: { type: String, default: 'none' }, // the unit of the first function in the count on the page
})
const { projects, unbound, create } = useLogMetrics()
const { busy, error, fields, clear, run } = useAction()

const draft = reactive({ name: '', query: '', project: null })
const made = ref(null)
watch(open, (v) => {
  if (!v) return
  made.value = null
  clear()
  const [asked] = props.choice.project ?? []
  Object.assign(draft, {
    query: props.choice.query, name: metricName(props.choice, props.unit),
    project: asked === '-' ? null : (asked ?? projects.value[0]?.value ?? null),
  })
}, { immediate: true })
watch(draft, clear)

const places = computed(() => [...projects.value, ...(unbound.value ? [{ value: null, label: t('sources.tokens.noProject') }] : [])])
const rest = computed(() => Object.fromEntries(LISTS.filter((k) => k !== 'project' && props.choice[k]?.length).map((k) => [k, props.choice[k]])))
const restText = computed(() => Object.entries(rest.value).map(([k, v]) => `${k}: ${v.join(', ')}`).join(' · '))
const labels = computed(() => labelNames((parseSteps(splitSteps(draft.query).steps ?? '')?.by ?? []).filter((f) => f !== 'project')))
const valid = computed(() => draft.name.trim() && !singleProblem(draft.query))

async function save() {
  const m = await run(() => create({ name: draft.name.trim(), project: draft.project, choice: { ...rest.value, query: draft.query.trim() } }))
  if (m) made.value = m
}
</script>

<template>
  <UiModal v-model:open="open" :width="620" :label="t('logs.metric.title')">
    <form v-if="choice" class="lmet" @submit.prevent="save">
      <header class="lmet__head">
        <div>
          <h2>{{ t('logs.metric.title') }}</h2>
          <p>{{ t('logs.metric.subtitle') }}</p>
        </div>
        <button type="button" class="lmet__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div v-if="made" class="lmet__body">
        <p>{{ t('logs.metric.done') }} <code>{{ made.name }}</code></p>
        <RouterLink :to="metricLink(made)">{{ t('logs.metric.open') }}</RouterLink>
      </div>
      <div v-else class="lmet__body">
        <div class="k-field">
          <span>{{ t('logs.metric.what') }}</span>
          <CountEditor v-model="draft.query" :choice="{ ...rest, project: [draft.project ?? '-'] }" single :every="false" :error="fields.query" />
          <small v-if="restText">{{ t('logs.metric.also', { what: restText }) }}</small>
        </div>
        <label v-if="places.length > 1" class="k-field">
          <span>{{ t('logs.page.project') }}</span>
          <UiSelect v-model="draft.project" :options="places" />
        </label>
        <label class="k-field">
          <span>{{ t('logs.metric.name') }}</span>
          <input v-model="draft.name" class="k-input lmet__mono" maxlength="120" spellcheck="false" autocapitalize="off" />
          <small v-if="fields.name" class="lmet__error">{{ fields.name }}</small>
        </label>
        <p class="lmet__note">
          {{ t(isCounter(draft.query) ? 'logs.metric.counter' : 'logs.metric.gauge') }}
          <template v-if="labels.length">{{ t('logs.metric.labels', { list: labels.join(', ') }) }}</template>
        </p>
      </div>

      <footer class="lmet__foot">
        <p v-if="error && !fields.name && !fields.query" class="lmet__error" role="alert">{{ error }}</p>
        <UiButton v-if="made" variant="primary" type="button" @click="open = false">{{ t('common.close') }}</UiButton>
        <template v-else>
          <UiButton variant="ghost" type="button" @click="open = false">{{ t('common.cancel') }}</UiButton>
          <UiButton variant="primary" type="submit" :disabled="!valid || busy">{{ t('logs.metric.create') }}</UiButton>
        </template>
      </footer>
    </form>
  </UiModal>
</template>

<style scoped>
.lmet__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.lmet__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.lmet__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.lmet__x {
  display: grid;
  flex: none;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.lmet__x:hover {
  background: var(--hover-bg);
}

.lmet__body {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 20px 24px 24px;
  font-size: 13.5px;
}

.lmet__body a {
  color: var(--blue-accent);
}

.lmet__mono {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
}

.lmet__note {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.lmet__error {
  font-size: 12.5px;
  color: var(--status-crit) !important;
}

.lmet__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

.lmet__foot p {
  flex: 1;
}
</style>
