<script setup>
import { computed, ref } from 'vue'
import { HeartPulse, Plus } from 'lucide-vue-next'
import { useChecks } from '@backend/checks'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import ChecksTable from './ChecksTable.vue'
import { usePreference } from '@/composables/usePreference'
import { isProblem, sortChecks } from '@/lib/checks'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Search, filters and the table of checks: the common section and the project tab
const props = defineProps({
  rows: { type: Array, required: true },
  project: { type: String, default: '' }, // only this project's checks
  canAdd: { type: Boolean, default: false },
})
defineEmits(['add'])
const state = defineModel('state', { type: String, default: 'all' })

const { ready, failed } = useChecks()
const query = ref('')
const groupBy = usePreference('checks.group', 'none', ['project', 'none'])

const FILTERS = { all: () => true, problems: isProblem, cert: (c) => !!c.cert && c.cert.tone !== 'ok' }
// "Certificate expiring" appears only when there is something to say
const options = computed(() =>
  Object.entries(FILTERS)
    .map(([value, fit]) => ({ value, n: props.rows.filter(fit).length }))
    .filter((o) => o.value !== 'cert' || o.n || state.value === 'cert')
    .map((o) => ({ value: o.value, label: t(`checks.list.${o.value}`, { n: o.n }) })))
const many = computed(() => !props.project && new Set(props.rows.map((c) => c.project.id)).size > 1)
const grouped = computed(() => many.value && groupBy.value === 'project')

const found = computed(() => {
  const words = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return sortChecks(props.rows.filter(FILTERS[state.value])).filter((c) => {
    const hay = normalize(`${c.name} ${c.target} ${c.host} ${c.project.name}`)
    return words.every((w) => hay.includes(w))
  })
})
const groups = computed(() => {
  if (!grouped.value) return [{ key: 'all', project: null, rows: found.value }]
  const by = Map.groupBy(found.value, (c) => c.project.id)
  return [...by].map(([id, rows]) => ({ key: id ?? '-', project: rows[0].project, rows })).sort((a, b) => !a.project.id - !b.project.id || a.project.name.localeCompare(b.project.name))
})
function reset() {
  query.value = ''
  state.value = 'all'
}
</script>

<template>
  <div class="chp">
    <p v-if="failed" class="chp__failed" role="alert">{{ failed }}</p>
    <UiEmpty v-if="ready && !rows.length" :icon="HeartPulse" :title="t('checks.list.noneTitle')" :text="t(project ? 'checks.list.noneProject' : 'checks.list.none')">
      <UiButton v-if="canAdd" variant="primary" @click="$emit('add')"><Plus />{{ t('checks.list.add') }}</UiButton>
    </UiEmpty>
    <template v-else-if="rows.length">
      <div class="chp__bar">
        <UiSearchInput v-model="query" :placeholder="t('checks.list.search')" class="chp__search" />
        <UiSegmented v-model="state" :options="options" size="sm" :label="t('checks.list.state')" />
        <UiSegmented
          v-if="many"
          v-model="groupBy"
          class="chp__group"
          :options="[
            { value: 'none', label: t('checks.list.groupNone') },
            { value: 'project', label: t('checks.list.groupProject') },
          ]"
          size="sm"
          :label="t('checks.list.group')"
        />
        <UiButton v-if="project && canAdd" class="chp__group" variant="ghost" size="sm" @click="$emit('add')"><Plus />{{ t('checks.list.add') }}</UiButton>
      </div>
      <ChecksTable v-if="found.length" :groups="groups" :hide-project="!!project" />
      <UiNothing v-else :text="t('checks.list.empty')" @reset="reset" />
    </template>
  </div>
</template>

<style scoped>
.chp__failed {
  margin-bottom: 14px;
  color: var(--crit-text);
}

.chp__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  margin-bottom: 14px;
}

.chp__search {
  flex: 1 1 240px;
  max-width: 340px;
}

.chp__group {
  margin-left: auto;
}

@media (max-width: 639.98px) {
  .chp__search {
    flex-basis: 100%;
    max-width: none;
  }

  .chp__group {
    margin-left: 0;
  }
}
</style>
