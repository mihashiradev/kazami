<script setup>
import { computed, ref } from 'vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import HostCard from '@/components/hosts/HostCard.vue'
import HostsTable from '@/components/hosts/HostsTable.vue'
import FleetMap from '@/components/hosts/FleetMap.vue'
import AddHostWizard from '@/components/hosts/AddHostWizard.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { usePreference } from '@/composables/usePreference'
import { groupRows, hostRow, isProblemHost, sortRows } from '@/lib/hostRows'
import { hostsOf } from '@/lib/projects'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Project hosts: the same cards, table and map as in the general section, but without the project filter.
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})

const tel = useTelemetry()
const all = computed(() => hostsOf(props.project.id))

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
  const problems = all.value.filter(isProblemHost).length
  const offline = all.value.filter((h) => !h.online).length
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
    .filter((h) => status.value === 'all' || (status.value === 'offline' ? !h.online : isProblemHost(h)))
    .filter((h) => tokens.every((tok) => haystack(h).includes(tok)))
})

const rows = computed(() => {
  void tel.state.updatedAt
  return sortRows(
    filtered.value.map((h) => hostRow(h, tel)),
    sort.value,
  )
})
const groups = computed(() => groupRows(rows.value, 'none'))
const cards = computed(() => sortRows(rows.value, { key: 'attention', dir: 'desc' }).map((r) => r.host))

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
        <TransitionGroup v-if="view === 'cards'" tag="div" name="host-grid" class="phosts__grid">
          <HostCard v-for="h in cards" :key="h.id" :host="h" />
        </TransitionGroup>
        <HostsTable v-else-if="view === 'table'" v-model:sort="sort" :groups="groups" />
        <FleetMap v-else :groups="groups" :metric="mapMetric" />
      </template>
      <div v-else class="ptab__empty">
        <p>{{ t('projects.hosts.noMatch') }}</p>
        <UiButton variant="ghost" @click="reset">{{ t('projects.tab.resetFilters') }}</UiButton>
      </div>
    </template>

    <div v-else class="ptab__empty">
      <p>{{ t('projects.hosts.empty', { name: project.name }) }}</p>
      <UiButton variant="primary" @click="wizardOpen = true">{{ t('projects.page.addHost') }}</UiButton>
    </div>
  </div>

  <AddHostWizard v-model:open="wizardOpen" :project="project.id" />
</template>

<style scoped src="./tab.css"></style>
<style scoped>
.phosts__grid {
  position: relative;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 12px;
}

.host-grid-move {
  transition: transform 0.35s var(--ease-out);
}

.host-grid-enter-active {
  transition: opacity 0.25s ease, transform 0.3s var(--ease-out);
}

.host-grid-leave-active {
  position: absolute;
  transition: opacity 0.15s ease;
}

.host-grid-enter-from,
.host-grid-leave-to {
  opacity: 0;
  transform: scale(0.98);
}
</style>
