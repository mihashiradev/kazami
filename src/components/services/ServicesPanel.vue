<script setup>
import { computed, ref } from 'vue'
import { Layers } from 'lucide-vue-next'
import { useClusters } from '@backend/clusters'
import { useServices } from '@backend/services'
import ClusterFilter from '@/components/clusters/ClusterFilter.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import ConnectModal from './ConnectModal.vue'
import ServicesTable from './ServicesTable.vue'
import { usePreference } from '@/composables/usePreference'
import { groupServices, isProblem, sortServices, typeLabel } from '@/lib/services'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Search, filters and the table of services: the common section and the project tab
const props = defineProps({
  project: { type: String, default: '' }, // only this project's services
})
const state = defineModel('state', { type: String, default: 'all' })

const { rows, ready, failed, canConnect } = useServices()
const query = ref('')
const { rows: clusters } = useClusters()
const cluster = ref('')
const groupBy = usePreference('services.group', 'kind', ['kind', 'project', 'none'])
const by = computed(() => (props.project && groupBy.value === 'project' ? 'kind' : groupBy.value))

const all = computed(() => (props.project ? rows.value.filter((s) => s.project.id === props.project) : rows.value))
const problems = computed(() => all.value.filter(isProblem))
const noMetrics = computed(() => all.value.filter((s) => s.metrics === 'off'))
const stateOptions = computed(() => [
  { value: 'all', label: t('services.list.all', { n: all.value.length }) },
  { value: 'problems', label: t('services.list.problems', { n: problems.value.length }) },
  { value: 'noMetrics', label: t('services.list.noMetrics', { n: noMetrics.value.length }) },
])
const groupOptions = computed(() => [
  { value: 'kind', label: t('services.list.groupKind') },
  ...(props.project ? [] : [{ value: 'project', label: t('services.list.groupProject') }]),
  { value: 'none', label: t('hosts.list.groupNone') },
])

const found = computed(() => {
  const words = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  const from = state.value === 'problems' ? problems.value : state.value === 'noMetrics' ? noMetrics.value : all.value
  return from
    .filter((s) => !cluster.value || (s.cluster?.id ?? 'none') === cluster.value)
    .filter((s) => {
      const hay = normalize(`${s.name} ${s.stack} ${typeLabel(s)} ${s.hosts.join(' ')}`)
      return words.every((w) => hay.includes(w))
    })
})
const groups = computed(() => groupServices(sortServices(found.value), by.value))

function reset() {
  query.value = ''
  state.value = 'all'
  cluster.value = ''
}

const connecting = ref(null)
const open = ref(false)
function connect(s) {
  connecting.value = s
  open.value = true
}
</script>

<template>
  <div class="svp">
    <p v-if="failed" class="svp__failed" role="alert">{{ failed }}</p>
    <UiEmpty v-if="ready && !all.length" :icon="Layers" :title="t('services.list.noneTitle')" :text="t('services.list.none')"><slot name="empty" /></UiEmpty>
    <template v-else-if="all.length">
      <div class="svp__bar">
        <UiSearchInput v-model="query" :placeholder="t('services.list.search')" class="svp__search" />
        <UiSegmented v-model="state" :options="stateOptions" size="sm" :label="t('services.list.state')" />
        <ClusterFilter v-model="cluster" :clusters="clusters" />
      </div>
      <div class="svp__bar">
        <span class="svp__label">{{ t('containers.list.groupBy') }}</span>
        <UiSegmented :model-value="by" :options="groupOptions" size="sm" :label="t('hosts.list.grouping')" @update:model-value="groupBy = $event" />
        <span class="svp__found tnum">
          {{ found.length === all.length ? t('hosts.list.shownAll') : t('hosts.list.found', { n: found.length, total: all.length }) }}
        </span>
      </div>

      <ServicesTable v-if="found.length" :groups="groups" :expand="!!query.trim() || state !== 'all' || !!cluster" :hide-project="!!project || by === 'project'" :can-connect="canConnect" @connect="connect" />
      <UiNothing v-else :text="t('services.list.empty')" @reset="reset" />
    </template>

    <ConnectModal v-if="connecting" v-model:open="open" :service="connecting" />
  </div>
</template>

<style scoped>
.svp__failed {
  margin-bottom: 14px;
  color: var(--crit-text);
}

.svp__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  margin-bottom: 14px;
}

.svp__search {
  flex: 1 1 240px;
  max-width: 340px;
}

.svp__label {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.svp__found {
  margin-left: auto;
  font-size: 12px;
  color: var(--color-ash-gray);
}

@media (max-width: 639.98px) {
  .svp__search {
    flex-basis: 100%;
    max-width: none;
  }
}
</style>
