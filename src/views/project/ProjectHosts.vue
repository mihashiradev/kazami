<script setup>
import { computed, ref } from 'vue'
import { hasAlerts, useFleet } from '@backend/fleet'
import UiAddTile from '@/components/ui/UiAddTile.vue'
import UiCardGrid from '@/components/ui/UiCardGrid.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import HostCard from '@/components/hosts/HostCard.vue'
import HostsTable from '@/components/hosts/HostsTable.vue'
import FleetMap from '@/components/hosts/FleetMap.vue'
import HostsEmpty from '@/components/hosts/HostsEmpty.vue'
import AddHostWizard from '@/components/hosts/AddHostWizard.vue'
import { usePreference } from '@/composables/usePreference'
import { groupRows, sortRows } from '@/lib/hostRows'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Project hosts: the same cards, table and map as in the general section, but without the project filter.
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})

const { rows: fleet, ready, failed, canAddTo } = useFleet()
const all = computed(() => fleet.value.filter((r) => r.project.id === props.project.id))

const query = ref('')
const status = ref('all')
const view = usePreference('project.hosts.view', 'cards', ['cards', 'table', 'map'])
const mapMetric = usePreference('project.mapMetric', 'cpu', ['cpu', 'mem', 'disk', 'load'])
const sort = ref({ key: 'attention', dir: 'desc' })
const wizardOpen = ref(false)

const viewOptions = [
  { value: 'cards', label: t('projects.hosts.viewCards') },
  { value: 'table', label: t('projects.hosts.viewTable') },
  { value: 'map', label: t('projects.hosts.viewMap') },
]
const metricOptions = [
  { value: 'cpu', label: 'CPU' },
  { value: 'mem', label: 'RAM' },
  { value: 'disk', label: t('projects.metric.disk') },
  { value: 'load', label: 'Load' },
]
const statusOptions = computed(() => {
  const problems = all.value.filter((r) => r.problem).length
  const offline = all.value.filter((r) => !r.host.online).length
  return [
    { value: 'all', label: `${t('common.all')} · ${all.value.length}` },
    { value: 'problems', label: `${t('projects.hosts.needAttention')} · ${problems}` },
    ...(offline ? [{ value: 'offline', label: `${t('projects.hosts.offline')} · ${offline}` }] : []),
  ]
})

const haystack = (h) => normalize([h.id, h.os, h.arch, h.ip, ...(h.tags ?? [])].join(' '))
const filtered = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return all.value
    .filter((r) => status.value === 'all' || (status.value === 'offline' ? !r.host.online : r.problem))
    .filter((r) => tokens.every((tok) => haystack(r.host).includes(tok)))
})

const groups = computed(() => groupRows(sortRows(filtered.value, sort.value), 'none'))
const cards = computed(() => sortRows(filtered.value, { key: 'attention', dir: 'desc' }))

function reset() {
  query.value = ''
  status.value = 'all'
}
</script>

<template>
  <div class="ptab">
    <template v-if="all.length">
      <div class="ptab__bar">
        <UiSearchInput v-model="query" :placeholder="t('projects.hosts.searchPlaceholder')" class="ptab__search" />
        <UiSegmented v-model="status" :options="statusOptions" size="sm" :label="t('projects.hosts.status')" />
      </div>
      <div class="ptab__bar">
        <UiSegmented v-model="view" :options="viewOptions" size="sm" :label="t('projects.hosts.view')" />
        <UiSegmented v-if="view === 'map'" v-model="mapMetric" :options="metricOptions" size="sm" :label="t('projects.hosts.mapMetric')" />
        <span class="ptab__found tnum">
          {{ filtered.length === all.length ? t('projects.tab.shownAll') : t('projects.tab.found', { n: filtered.length, total: all.length }) }}
        </span>
      </div>

      <template v-if="filtered.length">
        <UiCardGrid v-if="view === 'cards'" :count="cards.length">
          <HostCard v-for="r in cards" :key="r.id" :row="r" />
          <template v-if="canAddTo(project.id)" #tail><UiAddTile :title="t('hosts.list.add')" :text="t('hosts.list.addHint')" @add="wizardOpen = true" /></template>
        </UiCardGrid>
        <HostsTable v-else-if="view === 'table'" v-model:sort="sort" :groups="groups" :alerts="hasAlerts" />
        <FleetMap v-else :groups="groups" :metric="mapMetric" />
      </template>
      <UiNothing v-else :text="t('projects.hosts.noMatch')" @reset="reset" />
    </template>

    <p v-else-if="failed" role="alert">{{ failed }}</p>
    <HostsEmpty v-else-if="ready" :title="t('projects.overview.emptyTitle')" :can-add="canAddTo(project.id)" @add="wizardOpen = true" />

    <AddHostWizard v-model:open="wizardOpen" :project="project.id" />
  </div>
</template>

<style scoped src="./tab.css"></style>
