<script setup>
import { computed, ref, watch } from 'vue'
import CountBuilder from './CountBuilder.vue'
import { useLogFields } from '@backend/logCounts'
import { singleProblem } from '@/lib/logCount'
import { joinSteps, parseSteps, splitSteps, stepsText } from '@/lib/logSteps'
import { t } from '@/i18n'

// Counting over logs outside the logs page: a query line and the same builder below it.
// An alert and a metric need one number per group (single), and they have their own time step.
const query = defineModel({ type: String, required: true })
const props = defineProps({
  choice: { type: Object, default: () => ({}) }, // what else the lines are selected by: level, type, project, host, name
  single: { type: Boolean, default: false },
  every: { type: Boolean, default: true }, // whether a time step makes sense
  error: { type: String, default: '' },
})

const parts = computed(() => splitSteps(query.value))
const steps = computed(() => parseSteps(parts.value.steps ?? ''))
const setSteps = (next) => (query.value = joinSteps(parts.value.search, stepsText(next)))
const fields = useLogFields(() => ({ ...props.choice, query: parts.value.search }))

// While typing, we do not complain about unfinished input
const settled = ref(true)
let timer
watch(query, () => {
  settled.value = false
  clearTimeout(timer)
  timer = setTimeout(() => (settled.value = true), 800)
})
const problem = computed(() => props.error || (!settled.value ? '' : props.single ? singleProblem(query.value) : steps.value ? '' : t(parts.value.steps ? 'logs.count.wrong' : 'logs.single.none')))
</script>

<template>
  <div class="cedit">
    <input v-model="query" class="k-input cedit__text" spellcheck="false" autocapitalize="off" maxlength="2000" :aria-label="t('logs.single.query')" :placeholder="t('logs.single.placeholder')" />
    <CountBuilder v-if="steps" :steps="steps" :fields="fields" :single="single" :over-time="every" @change="setSteps" />
    <p v-if="problem" class="cedit__error" role="alert">{{ problem }}</p>
  </div>
</template>

<style scoped>
.cedit {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.cedit__text {
  width: 100%;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
}

.cedit :deep(.cbuild) {
  margin-bottom: 0;
}

.cedit__error {
  font-size: 12.5px;
  color: var(--status-crit);
}
</style>
