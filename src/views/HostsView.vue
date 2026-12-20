<script setup>
import { useRoute, useRouter } from 'vue-router'
import { computed, ref, watch } from 'vue'
import { Plus } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import TelemetryControls from '@/components/widgets/TelemetryControls.vue'
import HostCard from '@/components/hosts/HostCard.vue'
import HostsTable from '@/components/hosts/HostsTable.vue'
import FleetMap from '@/components/hosts/FleetMap.vue'
import AddHostWizard from '@/components/hosts/AddHostWizard.vue'
import { HOSTS, PROJECTS } from '@/data/mock'
import { useTelemetry } from '@/composables/useTelemetry'
import { usePreference } from '@/composables/usePreference'
import { groupRows, hostRow, isProblemHost, sortRows } from '@/lib/hostRows'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

const tel = useTelemetry()
const query = ref('')
const project = ref('all')
const status = ref('all')
// ?add=1: open the wizard right away (links from "Sources")
const route = useRoute()
const router = useRouter()
const wizardOpen = ref(route.query.add === '1')
watch(wizardOpen, (v) => {
  if (!v && route.query.add) router.replace({ query: { ...route.query, add: undefined } })
})

// The view and grouping are remembered. By default: up to two dozen hosts
// get cards, more get a table where everything is visible at once.
const view = usePreference('hosts.view', HOSTS.length > 24 ? 'table' : 'cards', ['cards', 'table', 'map'])
const groupBy = usePreference('hosts.group', 'none', ['none', 'project'])
const mapMetric = usePreference('hosts.mapMetric', 'cpu', ['cpu', 'mem', 'disk', 'load'])
const sort = ref({ key: 'attention', dir: 'desc' })

const offline = HOSTS.filter((h) => !h.online).length
const problems = HOSTS.filter(isProblemHost).length

const viewOptions = [
  { value: 'cards', label: t('hosts.list.viewCards') },
  { value: 'table', label: t('hosts.list.viewTable') },
  { value: 'map', label: t('hosts.list.viewMap') },
]
const groupOptions = [
  { value: 'none', label: t('hosts.list.groupNone') },
  { value: 'project', label: t('hosts.list.groupProject') },
]
const metricOptions = [
  { value: 'cpu', label: 'CPU' },
  { value: 'mem', label: 'RAM' },
  { value: 'disk', label: t('hosts.chart.disk') },
  { value: 'load', label: 'Load' },
]
const projectOptions = [{ value: 'all', label: t('hosts.list.allProjects') }, ...PROJECTS.map((p) => ({ value: p.id, label: p.name }))]
const statusOptions = [
  { value: 'all', label: t('common.all') },
  { value: 'problems', label: t('hosts.list.statusProblems', { n: problems }) },
  { value: 'offline', label: t('hosts.list.statusOffline', { n: offline }) },
]

const haystack = (h) => normalize([h.id, h.os, h.arch, h.ip, ...(h.tags ?? [])].join(' '))

const filtered = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return HOSTS.filter((h) => project.value === 'all' || h.project === project.value)
    .filter((h) => status.value === 'all' || (status.value === 'offline' ? !h.online : isProblemHost(h)))
    .filter((h) => tokens.every((tok) => haystack(h).includes(tok)))
})

// Rows with current values; recalculated on every telemetry update
const rows = computed(() => {
  void tel.state.updatedAt
  return sortRows(
    filtered.value.map((h) => hostRow(h, tel)),
    sort.value,
  )
})
const groups = computed(() => groupRows(rows.value, groupBy.value))

// Cards: first what needs attention, then by name
const cards = computed(() => sortRows(rows.value, { key: 'attention', dir: 'desc' }).map((r) => r.host))

function reset() {
  query.value = ''
  project.value = 'all'
  status.value = 'all'
}

const summary = t('hosts.list.summary', { count: t('hosts.count', HOSTS.length), online: HOSTS.length - offline })
</script>

<template>
  <PageTopBar :title="t('hosts.list.title')">
    <TelemetryControls class="hide-sm" />
    <UiButton variant="primary" size="sm" @click="wizardOpen = true">
      <Plus />
      <span class="hide-sm">{{ t('hosts.list.add') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="hosts-page">
    <header class="hosts-page__head">
      <div>
        <h1>{{ t('hosts.list.title') }}</h1>
        <p class="tnum">{{ summary }}<template v-if="offline"> · <span class="is-crit">{{ t('hosts.list.offline', { n: offline }) }}</span></template></p>
      </div>
    </header>

    <div class="hosts-page__toolbar">
      <UiSearchInput v-model="query" :placeholder="t('hosts.list.search')" class="hosts-page__search" />
      <UiSegmented v-model="project" :options="projectOptions" size="sm" :label="t('hosts.list.project')" />
      <UiSegmented v-model="status" :options="statusOptions" size="sm" :label="t('hosts.list.status')" />
    </div>

    <div class="hosts-page__viewbar">
      <UiSegmented v-model="view" :options="viewOptions" size="sm" :label="t('hosts.list.view')" />
      <UiSegmented v-if="view !== 'cards'" v-model="groupBy" :options="groupOptions" size="sm" :label="t('hosts.list.grouping')" />
      <UiSegmented v-if="view === 'map'" v-model="mapMetric" :options="metricOptions" size="sm" :label="t('hosts.list.mapMetric')" />
      <span class="hosts-page__found tnum">
        {{ filtered.length === HOSTS.length ? t('hosts.list.shownAll') : t('hosts.list.found', { n: filtered.length, total: HOSTS.length }) }}
      </span>
    </div>

    <template v-if="filtered.length">
      <TransitionGroup v-if="view === 'cards'" tag="div" name="host-grid" class="hosts-page__grid">
        <HostCard v-for="h in cards" :key="h.id" :host="h" />
      </TransitionGroup>
      <HostsTable v-else-if="view === 'table'" v-model:sort="sort" :groups="groups" />
      <FleetMap v-else :groups="groups" :metric="mapMetric" />
    </template>

    <div v-else class="hosts-page__empty">
      <p>{{ t('hosts.list.empty') }}</p>
      <UiButton variant="ghost" @click="reset">{{ t('hosts.list.resetFilters') }}</UiButton>
    </div>
  </div>

  <AddHostWizard v-model:open="wizardOpen" />
</template>

<style scoped>
.hosts-page {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.hosts-page__head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 22px;
}

.hosts-page__head h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.hosts-page__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.is-crit {
  color: var(--status-crit);
}

.hosts-page__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  margin-bottom: 20px;
}

.hosts-page__viewbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  margin: -6px 0 16px;
}

.hosts-page__found {
  margin-left: auto;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.hosts-page__search {
  flex: 1 1 240px;
  max-width: 340px;
}

.hosts-page__grid {
  position: relative;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 12px;
}

.host-grid-move {
  transition: transform 0.4s var(--ease-out);
}

.host-grid-enter-active {
  transition: opacity 0.3s ease, transform 0.35s var(--ease-out);
}

.host-grid-leave-active {
  transition: opacity 0.14s ease, transform 0.14s ease;
}

.host-grid-enter-from,
.host-grid-leave-to {
  opacity: 0;
  transform: scale(0.97);
}

.hosts-page__empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 14px;
  padding: 48px 0;
  font-size: 14px;
  color: var(--color-slate-gray);
}

@container (max-width: 560px) {
  .hosts-page__search {
    max-width: none;
    flex-basis: 100%;
  }
}

@media (max-width: 1023.98px) {
  .hosts-page {
    padding: 24px 28px 64px;
  }
}

@media (max-width: 639.98px) {
  .hosts-page {
    padding: 18px 14px 56px;
  }
}
</style>
