<script setup>
import { computed } from 'vue'
import RuleSources from './RuleSources.vue'
import CountEditor from '@/components/logs/CountEditor.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { LOG_WINDOWS, forLabel } from '@/lib/alerting'
import { t } from '@/i18n'

// Condition of a counting rule: what to count, over what time and over which lines
const rule = defineModel({ type: Object, required: true })
defineProps({ fields: { type: Object, default: () => ({}) } })

const log = computed({ get: () => rule.value.log, set: (v) => (rule.value.log = v) })
const windows = computed(() => (LOG_WINDOWS.some((w) => w.value === log.value.windowMs) ? LOG_WINDOWS : [...LOG_WINDOWS, { value: log.value.windowMs, label: forLabel(log.value.windowMs) }]))
const choice = computed(() => {
  const { level, type, host, name } = log.value
  return { level, type, host, name, project: rule.value.project ? [rule.value.project] : [] }
})
const EXAMPLES = ['level:error | count by name', '| p95(duration_ms) by path', '| uniq(user) by name']
</script>

<template>
  <div class="k-field">
    <span>{{ t('alerts.count.query') }}</span>
    <CountEditor v-model="rule.query" :choice="choice" single :every="false" :error="fields.query" />
    <small>{{ t('alerts.count.hint') }}</small>
    <div class="rcount__examples">
      <span>{{ t('alerts.log.examples') }}</span>
      <button v-for="e in EXAMPLES" :key="e" type="button" @click="rule.query = e">{{ e }}</button>
    </div>
  </div>

  <label class="k-field">
    <span>{{ t('alerts.count.window') }}</span>
    <UiSelect v-model="log.windowMs" :options="windows" />
  </label>

  <RuleSources v-model="log" :fields="fields" />
  <p v-if="log.type.length" class="rcount__type">
    {{ t('logs.metric.also', { what: `type: ${log.type.join(', ')}` }) }}
    <button type="button" @click="log.type = []">{{ t('logs.page.resetAll') }}</button>
  </p>
</template>

<style scoped>
.rcount__type {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.rcount__type button {
  margin-left: 4px;
  color: var(--color-ink-soft);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.rcount__examples {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.rcount__examples button {
  height: 24px;
  padding: 0 9px;
  border-radius: 9999px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  color: var(--color-ink-soft);
  background: var(--surface-card-mist);
}

.rcount__examples button:hover {
  background: var(--active-bg);
}
</style>
