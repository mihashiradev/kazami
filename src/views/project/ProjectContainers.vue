<script setup>
import { computed, ref } from 'vue'
import { Boxes } from 'lucide-vue-next'
import { useFleetContainers } from '@backend/fleet'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import FleetContainersTable from '@/components/containers/FleetContainersTable.vue'
import ContainerStateBar from '@/components/containers/ContainerStateBar.vue'
import { usePreference } from '@/composables/usePreference'
import { groupContainers, isProblem, sortContainers } from '@/lib/containerRows'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Containers of all project hosts: states, search, grouping by host, compose or image.
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})

const { rows: fleet, ready, failed } = useFleetContainers()
const all = computed(() => fleet.value.filter((c) => c.project.id === props.project.id))

const query = ref('')
const state = ref('all')
const groupBy = usePreference('project.containers.group', 'host', ['none', 'host', 'compose', 'image'])
const sort = ref({ key: 'attention', dir: 'desc' })

const groupOptions = [
  { value: 'none', label: t('projects.containers.groupNone') },
  { value: 'host', label: t('projects.containers.groupHost') },
  { value: 'compose', label: 'Compose' },
  { value: 'image', label: t('projects.containers.groupImage') },
]
const stateOptions = computed(() => {
  const n = (k) => all.value.filter((c) => c.stateKey === k).length
  return [
    { value: 'all', label: `${t('common.all')} · ${all.value.length}` },
    { value: 'problems', label: `${t('projects.containers.problems')} · ${all.value.filter(isProblem).length}` },
    ...(n('stopped') ? [{ value: 'stopped', label: `${t('projects.containers.stopped')} · ${n('stopped')}` }] : []),
    ...(n('silent') ? [{ value: 'silent', label: `${t('projects.containers.silent')} · ${n('silent')}` }] : []),
  ]
})

const matchesState = (c) => state.value === 'all' || (state.value === 'problems' ? isProblem(c) : c.stateKey === state.value)
const filtered = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return all.value.filter(matchesState).filter((c) => {
    const hay = normalize(`${c.name} ${c.image} ${c.compose} ${c.host}`)
    return tokens.every((tok) => hay.includes(tok))
  })
})
const rows = computed(() => sortContainers(filtered.value, sort.value))
const groups = computed(() => groupContainers(rows.value, groupBy.value))

function reset() {
  query.value = ''
  state.value = 'all'
}
</script>

<template>
  <div class="ptab">
    <template v-if="all.length">
      <ContainerStateBar v-model="state" :rows="all" class="pctr__states" />
      <div class="ptab__bar">
        <UiSearchInput v-model="query" :placeholder="t('projects.containers.searchPlaceholder')" class="ptab__search" />
        <UiSegmented v-model="state" :options="stateOptions" size="sm" :label="t('projects.containers.state')" />
      </div>
      <div class="ptab__bar">
        <UiSegmented v-model="groupBy" :options="groupOptions" size="sm" :label="t('projects.containers.grouping')" />
        <span class="ptab__found tnum">
          {{ filtered.length === all.length ? t('projects.tab.shownAll') : t('projects.tab.found', { n: filtered.length, total: all.length }) }}
        </span>
      </div>

      <FleetContainersTable v-if="rows.length" v-model:sort="sort" :groups="groups" :hide-host="groupBy === 'host'" />
      <UiNothing v-else :text="t('projects.containers.noMatch')" @reset="reset" />
    </template>

    <p v-else-if="failed" role="alert">{{ failed }}</p>
    <UiEmpty v-else-if="ready" :icon="Boxes" :title="t('containers.list.noneTitle')" :text="all.length || !summary?.hosts ? t('containers.list.none') : t('projects.containers.empty')" />
  </div>
</template>

<style scoped src="./tab.css"></style>
<style scoped>
.pctr__states {
  margin-bottom: 6px;
}
</style>
