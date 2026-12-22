<script setup>
import { computed } from 'vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiTagsInput from '@/components/ui/UiTagsInput.vue'
import { LEVELS, LEVEL_LABEL } from '@/lib/logFields'
import { LOG_WINDOWS, forLabel } from '@/lib/alerting'
import { t } from '@/i18n'

// Condition of a log rule: which words to search for, where, and how many lines mean trouble.
const rule = defineModel({ type: Object, required: true })
defineProps({ fields: { type: Object, default: () => ({}) } })

const EXAMPLES = ['database connection failed', 'connection reset', 'out of memory', 'panic', '5**']
const log = computed(() => rule.value.log)
const windows = computed(() => (LOG_WINDOWS.some((w) => w.value === log.value.windowMs) ? LOG_WINDOWS : [...LOG_WINDOWS, { value: log.value.windowMs, label: forLabel(log.value.windowMs) }]))

const add = (word) => !log.value.words.includes(word) && log.value.words.push(word)
function toggleLevel(l) {
  const i = log.value.level.indexOf(l)
  if (i >= 0) log.value.level.splice(i, 1)
  else log.value.level.push(l)
}
</script>

<template>
  <div class="k-field">
    <span>{{ t('alerts.log.words') }}</span>
    <UiTagsInput v-model="log.words" class="rlog__tags" :placeholder="log.words.length ? '' : t('alerts.log.wordsPlaceholder')" />
    <small v-if="fields.words" class="rlog__error">{{ fields.words }}</small>
    <small>{{ t('alerts.log.wordsHint') }}</small>
    <div class="rlog__examples">
      <span>{{ t('alerts.log.examples') }}</span>
      <button v-for="w in EXAMPLES" :key="w" type="button" @click="add(w)">{{ w }}</button>
    </div>
  </div>

  <div class="k-field">
    <span>{{ t('alerts.log.without') }}</span>
    <UiTagsInput v-model="log.without" class="rlog__tags" :placeholder="log.without.length ? '' : t('alerts.log.withoutPlaceholder')" />
    <small v-if="fields.without" class="rlog__error">{{ fields.without }}</small>
  </div>

  <div class="rlog__grid">
    <label class="k-field">
      <span>{{ t('alerts.log.count') }}</span>
      <input v-model="rule.threshold" type="number" min="1" step="1" class="k-input" />
      <small v-if="fields.threshold" class="rlog__error">{{ fields.threshold }}</small>
    </label>
    <label class="k-field">
      <span>{{ t('alerts.log.window') }}</span>
      <UiSelect v-model="log.windowMs" :options="windows" />
    </label>
  </div>

  <div class="k-field">
    <span>{{ t('alerts.log.levels') }} <small>— {{ t('alerts.log.levelsHint') }}</small></span>
    <div class="rlog__levels" role="group" :aria-label="t('alerts.log.levels')">
      <button v-for="l in LEVELS" :key="l" type="button" :aria-pressed="log.level.includes(l)" @click="toggleLevel(l)">{{ LEVEL_LABEL[l] }}</button>
    </div>
  </div>

  <div class="rlog__grid">
    <div class="k-field">
      <span>{{ t('alerts.log.names') }}</span>
      <UiTagsInput v-model="log.name" :placeholder="log.name.length ? '' : t('alerts.log.any')" />
      <small v-if="fields.name && log.name.length" class="rlog__error">{{ fields.name }}</small>
    </div>
    <div class="k-field">
      <span>{{ t('alerts.log.hosts') }}</span>
      <UiTagsInput v-model="log.host" :placeholder="log.host.length ? '' : t('alerts.log.any')" />
    </div>
  </div>
</template>

<style scoped>
.rlog__tags {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
}

.rlog__error {
  color: var(--status-crit) !important;
}

.rlog__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.rlog__examples,
.rlog__levels {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.rlog__examples button,
.rlog__levels button {
  height: 24px;
  padding: 0 9px;
  border-radius: 9999px;
  color: var(--color-ink-soft);
  background: var(--surface-card-mist);
}

.rlog__examples button {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
}

.rlog__levels button {
  height: 28px;
  padding: 0 12px;
  font-size: 12.5px;
}

.rlog__examples button:hover,
.rlog__levels button:hover {
  background: var(--active-bg);
}

.rlog__levels button[aria-pressed='true'] {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

@media (max-width: 899.98px) {
  .rlog__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
