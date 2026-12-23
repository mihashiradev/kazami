<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Controls } from '@backend/controls'
import { useFleet, useFleetContainers } from '@backend/fleet'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import FleetContainersTable from '@/components/containers/FleetContainersTable.vue'
import ContainerStateBar from '@/components/containers/ContainerStateBar.vue'
import { usePreference } from '@/composables/usePreference'
import { STATES, groupContainers, isProblem, sortContainers } from '@/lib/containerRows'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// All containers of the fleet in one place: what went down, what is in a restart loop,
// where one image runs in different versions. The state filter lives in the URL
// (?state=problems), so that an alert or the overview can link to the list.
const route = useRoute()
const router = useRouter()
const { rows: all, ready, failed } = useFleetContainers()
const { projects } = useFleet()

const STATE_KEYS = ['all', 'problems', ...STATES.map((s) => s.key)]

const query = ref('')
const project = ref('all')
const state = ref(STATE_KEYS.includes(route.query.state) ? route.query.state : 'all')
const groupBy = usePreference('containers.group', 'none', ['none', 'host', 'compose', 'service', 'image'])
const sort = ref({ key: 'attention', dir: 'desc' })

watch(state, (v) => router.replace({ query: { ...route.query, state: v === 'all' ? undefined : v } }))
watch(
  () => route.query.state,
  (v) => (state.value = STATE_KEYS.includes(v) ? v : 'all'),
)

// Summary of the whole fleet, ignoring filters, so that the overall picture is visible
const counts = computed(() => Object.fromEntries(STATES.map((s) => [s.key, all.value.filter((c) => c.stateKey === s.key).length])))
const problemCount = computed(() => all.value.filter(isProblem).length)

const stateOptions = computed(() => [
  { value: 'all', label: t('containers.filterAll', { n: all.value.length }) },
  { value: 'problems', label: t('containers.filterProblems', { n: problemCount.value }) },
  ...(counts.value.stopped ? [{ value: 'stopped', label: `${t('containers.states.stopped')} · ${counts.value.stopped}` }] : []),
  ...(counts.value.silent ? [{ value: 'silent', label: `${t('containers.states.silent')} · ${counts.value.silent}` }] : []),
])
const projectOptions = computed(() => [{ value: 'all', label: t('hosts.list.allProjects') }, ...projects.value.map((p) => ({ value: p.id, label: p.name }))])
const groupOptions = [
  { value: 'none', label: t('hosts.list.groupNone') },
  { value: 'host', label: t('containers.list.groupHost') },
  { value: 'compose', label: t('containers.list.groupStack') },
  { value: 'service', label: t('containers.list.groupService') },
  { value: 'image', label: t('containers.list.groupImage') },
]

const matchesState = (c) =>
  state.value === 'all' || (state.value === 'problems' ? isProblem(c) : c.stateKey === state.value)

const filtered = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return all.value
    .filter((c) => project.value === 'all' || c.project.id === project.value)
    .filter(matchesState)
    .filter((c) => {
      const hay = normalize(`${c.name} ${c.image} ${c.compose} ${c.service} ${c.host}`)
      return tokens.every((tok) => hay.includes(tok))
    })
})

const rows = computed(() => sortContainers(filtered.value, sort.value))
const groups = computed(() => groupContainers(rows.value, groupBy.value))

function reset() {
  query.value = ''
  project.value = 'all'
  state.value = 'all'
}

const summary = computed(() =>
  t('containers.countOnHosts', {
    containers: t('containers.count', all.value.length),
    hosts: t('containers.onHosts', new Set(all.value.map((c) => c.host)).size),
  }),
)
</script>

<template>
  <PageTopBar :title="t('containers.list.title')">
    <Controls class="hide-sm" />
  </PageTopBar>

  <div class="ctrs-page">
    <header class="ctrs-page__head">
      <h1>{{ t('containers.list.title') }}</h1>
      <p v-if="all.length" class="tnum">
        {{ summary }}<template v-if="problemCount"> · <span class="is-crit">{{ t('hosts.needAttention', problemCount) }}</span></template>
      </p>
    </header>

    <p v-if="failed" class="is-crit" role="alert">{{ failed }}</p>
    <div v-if="ready && !all.length" class="ctrs-page__empty"><p>{{ t('containers.list.none') }}</p></div>

    <template v-if="all.length">
      <ContainerStateBar v-model="state" :rows="all" class="ctrs-states" />

      <div class="ctrs-page__toolbar">
        <UiSearchInput v-model="query" :placeholder="t('containers.list.search')" class="ctrs-page__search" />
        <UiSegmented v-model="state" :options="stateOptions" size="sm" :label="t('containers.list.state')" />
        <UiSegmented v-model="project" :options="projectOptions" size="sm" :label="t('hosts.list.project')" />
      </div>

      <div class="ctrs-page__viewbar">
        <span class="ctrs-page__label">{{ t('containers.list.groupBy') }}</span>
        <UiSegmented v-model="groupBy" :options="groupOptions" size="sm" :label="t('hosts.list.grouping')" />
        <span class="ctrs-page__found tnum">
          {{ filtered.length === all.length ? t('hosts.list.shownAll') : t('hosts.list.found', { n: filtered.length, total: all.length }) }}
        </span>
      </div>

      <FleetContainersTable v-if="rows.length" v-model:sort="sort" :groups="groups" :hide-host="groupBy === 'host'" />

      <div v-else class="ctrs-page__empty">
        <p>{{ t('containers.list.empty') }}</p>
        <UiButton variant="ghost" @click="reset">{{ t('hosts.list.resetFilters') }}</UiButton>
      </div>
    </template>
  </div>
</template>

<style scoped>
.ctrs-page {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.ctrs-page__head {
  margin-bottom: 18px;
}

.ctrs-page__head h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.ctrs-page__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.is-crit {
  color: var(--status-crit);
}

/* ——— State bar ——— */
.ctrs-states {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-bottom: 22px;
}

.ctrs-page__toolbar,
.ctrs-page__viewbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  margin-bottom: 14px;
}

.ctrs-page__viewbar {
  margin-bottom: 16px;
}

.ctrs-page__label {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.ctrs-page__found {
  margin-left: auto;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.ctrs-page__search {
  flex: 1 1 240px;
  max-width: 340px;
}

.ctrs-page__empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 14px;
  padding: 48px 0;
  font-size: 14px;
  color: var(--color-slate-gray);
}

@container (max-width: 560px) {
  .ctrs-page__search {
    max-width: none;
    flex-basis: 100%;
  }
}

@media (max-width: 1023.98px) {
  .ctrs-page {
    padding: 24px 28px 64px;
  }
}

@media (max-width: 639.98px) {
  .ctrs-page {
    padding: 18px 14px 56px;
  }
}
</style>
