<script setup>
import { Plus, X } from 'lucide-vue-next'
import UiSelect from '@/components/ui/UiSelect.vue'
import { MATCH_OPS } from '@/lib/alerting'
import { t } from '@/i18n'

// Label conditions: host = "db-01", severity =~ "critical|warning".
// Empty matches everything.
const model = defineModel({ type: Array, required: true })
defineProps({
  labelHints: { type: Array, default: () => ['alertname', 'severity', 'project', 'host', 'container', 'service', 'team'] },
  valueHints: { type: Object, default: () => ({}) }, // { host: [...], ... }
  emptyText: { type: String, default: () => t('alerts.matchers.empty') },
})

const add = () => model.value.push({ label: 'host', op: '=', value: '' })
const remove = (i) => model.value.splice(i, 1)
const listId = (k) => `mv-${k}`
</script>

<template>
  <div class="matchers">
    <p v-if="!model.length" class="matchers__empty">{{ emptyText }}</p>
    <div v-for="(m, i) in model" :key="i" class="matchers__row">
      <input v-model="m.label" class="k-input is-mono" list="matcher-labels" :placeholder="t('alerts.matchers.label')" spellcheck="false" />
      <UiSelect v-model="m.op" :options="MATCH_OPS" size="sm" class="matchers__op" />
      <input v-model="m.value" class="k-input is-mono" :list="valueHints[m.label] ? listId(m.label) : undefined" :placeholder="t('alerts.matchers.value')" spellcheck="false" />
      <button type="button" class="matchers__x" :aria-label="t('alerts.matchers.remove')" @click="remove(i)"><X :size="14" /></button>
    </div>
    <button type="button" class="matchers__add" @click="add"><Plus :size="14" />{{ t('alerts.matchers.add') }}</button>

    <datalist id="matcher-labels">
      <option v-for="l in labelHints" :key="l" :value="l" />
    </datalist>
    <datalist v-for="(vals, k) in valueHints" :id="listId(k)" :key="k">
      <option v-for="v in vals" :key="v" :value="v" />
    </datalist>
  </div>
</template>

<style scoped>
.matchers {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.matchers__empty {
  font-size: 12.5px;
  color: var(--color-ash-gray);
}

.matchers__row {
  display: grid;
  grid-template-columns: minmax(0, 1.1fr) 64px minmax(0, 1.2fr) 26px;
  gap: 6px;
  align-items: center;
}

.matchers__row .k-input {
  height: 30px;
  padding: 0 9px;
}

.matchers__op :deep(select) {
  height: 30px;
  padding: 0 22px 0 10px;
}

.matchers__x {
  display: grid;
  place-items: center;
  width: 26px;
  height: 30px;
  border-radius: 8px;
  color: var(--color-ash-gray);
}

.matchers__x:hover {
  color: var(--status-crit);
  background: var(--hover-bg);
}

.matchers__add {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  align-self: flex-start;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.matchers__add:hover {
  color: var(--color-ink-black);
}
</style>
