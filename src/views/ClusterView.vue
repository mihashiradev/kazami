<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { EllipsisVertical, Pencil, Plus, Trash2 } from 'lucide-vue-next'
import { clustersCount, clustersOn, useClusterPage } from '@backend/clusters'
import { Controls } from '@backend/controls'
import EventsCard from '@/components/aside/EventsCard.vue'
import FactsCard from '@/components/aside/FactsCard.vue'
import LinksCard from '@/components/aside/LinksCard.vue'
import PageSplit from '@/components/aside/PageSplit.vue'
import SelectionBar from '@/components/charts/SelectionBar.vue'
import TimelinePanel from '@/components/charts/TimelinePanel.vue'
import ClusterNodes from '@/components/clusters/ClusterNodes.vue'
import ClusterServices from '@/components/clusters/ClusterServices.vue'
import ClustersOff from '@/components/clusters/ClustersOff.vue'
import ClusterTroubles from '@/components/clusters/ClusterTroubles.vue'
import ClusterVolumes from '@/components/clusters/ClusterVolumes.vue'
import ConnectCluster from '@/components/clusters/ConnectCluster.vue'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useAction } from '@/composables/useAction'
import { provideCrosshair } from '@/composables/useCrosshair'
import { provideTimeSelection } from '@/composables/useTimeSelection'
import { CLUSTER_KIND, isKube, nodeState, roleText, say, sortClusterServices } from '@/lib/clusters'
import { agoText } from '@/lib/format'
import { t } from '@/i18n'

// Cluster page: what is wrong with it in one phrase, what fails to start and why, servers, services and the desired number of containers
const route = useRoute()
const router = useRouter()
provideCrosshair()
provideTimeSelection()
const { state, failed, c, points, groups, states, volumes, events, canChange, rename, forget } = useClusterPage(() => route.params.id)

const crumbs = computed(() => (clustersCount.value > 1 ? [{ label: t('nav.clusters'), to: '/clusters' }] : []))
const kind = computed(() => c.value.kind)
const tabs = computed(() => [
  { value: 'summary', label: t('services.page.tabSummary') },
  { value: 'nodes', label: say(kind.value, 'page.tabNodes', { n: c.value.nodes.length }) },
  { value: 'services', label: t('clusters.page.tabServices', { n: c.value.services.length }) },
  ...(volumes.value.length ? [{ value: 'volumes', label: t('clusters.page.tabVolumes', { n: volumes.value.length }) }] : []),
])
const tab = computed({
  get: () => (tabs.value.some((x) => x.value === route.query.tab) ? route.query.tab : 'summary'),
  set: (v) => router.replace({ query: { ...route.query, tab: v === 'summary' ? undefined : v } }),
})
// No agent on the nodes: this happens in the cloud, where nothing can be installed on them
const noNodes = computed(() => isKube(kind.value) && !c.value.problem && c.value.nodes.length > 0 && c.value.nodes.every((n) => !n.host))
const services = computed(() => sortClusterServices(c.value.services))
const near = computed(() => c.value.nodes.map((n) => ({ id: n.id, to: n.host ? `/hosts/${n.host}` : { query: { tab: 'nodes' } }, dot: nodeState(n, kind.value).dot, name: n.name, note: nodeState(n, kind.value).tone === 'ok' ? roleText(n, kind.value) : nodeState(n, kind.value).label })))
const facts = computed(() => {
  const managers = c.value.nodes.filter((n) => n.role === 'manager')
  return [
    { key: t('clusters.page.kind'), value: `${CLUSTER_KIND[c.value.kind]} ${c.value.version}` },
    // The cloud manages the cluster itself and does not show such nodes
    ...(managers.length ? [{ key: say(kind.value, 'page.managers'), value: t('clusters.col.of', { n: managers.filter((n) => n.state === 'ready').length, total: managers.length }) }] : []),
    { key: t('clusters.page.cores'), value: String(c.value.nodes.reduce((n, x) => n + x.cores, 0)) },
    { key: t('hosts.chart.memory'), value: t('hosts.unit.gbN', { n: Math.round(c.value.nodes.reduce((n, x) => n + x.memGb, 0)) }) },
    isKube(kind.value)
      ? { key: t('clusters.page.warnings'), value: t('clusters.page.inLogs'), to: { path: '/logs', query: { type: 'cluster', name: c.value.name } } }
      : { key: t('clusters.page.speaker'), value: c.value.speaker || '—', to: c.value.speaker ? `/hosts/${c.value.speaker}` : undefined },
  ]
})
const short = computed(() => groups.value.reduce((n, g) => n + g.lanes.length, 0) < 3)

const adding = ref(false)
const asking = ref('') // rename | forget
const name = ref('')
const { busy, error, run } = useAction()
function ask(what) {
  name.value = c.value.name
  asking.value = what
}
async function confirm() {
  const what = asking.value
  await run(() => (what === 'rename' ? rename(name.value.trim()) : forget.value()))
  if (error.value) return
  asking.value = ''
  if (what === 'forget') router.replace('/clusters')
}
</script>

<template>
  <PageTopBar :title="c?.name ?? t('nav.clusters')" :crumbs="crumbs">
    <Controls v-if="clustersOn" class="hide-sm" />
  </PageTopBar>

  <div v-if="!clustersOn" class="clu"><ClustersOff /></div>
  <template v-else>
    <p v-if="failed" class="clu__failed" role="alert">{{ failed }}</p>
    <div v-if="state === 'missing'" class="clu clu--missing">
      <h1>{{ t('clusters.page.notFound') }}</h1>
      <p>{{ t('clusters.page.notFoundText') }}</p>
      <UiButton as="RouterLink" to="/clusters" variant="primary">{{ t('clusters.page.all') }}</UiButton>
    </div>

    <div v-else-if="c" :key="c.id" class="clu">
      <header class="clu__head">
        <div>
          <div class="clu__title">
            <UiStatusDot :status="c.dot" />
            <h1>{{ c.name }}</h1>
            <UiBadge :tone="c.tone">{{ c.label }}</UiBadge>
          </div>
          <p>{{ c.phrase }}</p>
          <ul>
            <li v-if="c.project"><UiLetterBadge :letter="c.project.letter" :tint="c.project.tint" size="xs" />{{ c.project.name }}</li>
            <li>{{ CLUSTER_KIND[c.kind] }} {{ c.version }}</li>
          </ul>
        </div>
        <UiPopover v-if="canChange" :width="230" align="end">
          <template #trigger="{ toggle }"><UiButton size="sm" icon-only :aria-label="t('common.more')" @click="toggle"><EllipsisVertical /></UiButton></template>
          <template #default="{ close }">
            <div class="clu__menu">
              <button type="button" @click="(ask('rename'), close())"><Pencil :size="14" />{{ t('clusters.page.rename') }}</button>
              <button type="button" @click="((adding = true), close())"><Plus :size="14" />{{ t('clusters.connect.another') }}</button>
              <button v-if="forget" type="button" class="is-danger" @click="(ask('forget'), close())"><Trash2 :size="14" />{{ t('clusters.page.forget') }}</button>
            </div>
          </template>
        </UiPopover>
      </header>

      <p v-if="c.problem === 'no_agent'" class="clu__note">{{ t('clusters.page.noAgent') }}</p>
      <p v-else-if="c.state === 'silent'" class="clu__note">{{ t(isKube(kind) ? 'clusters.page.silentKube' : 'clusters.page.silent', { ago: agoText(c.reportedAt), host: c.speaker || '—' }) }}</p>
      <p v-else-if="c.problem === 'no_leader'" class="clu__note is-crit">{{ t('clusters.page.noLeader') }}</p>
      <p v-if="c.denied?.length" class="clu__note">{{ t('clusters.page.denied', { what: c.denied.join(', ') }) }}</p>
      <p v-if="noNodes" class="clu__note">{{ t('clusters.page.noNodes') }}</p>
      <p v-if="c.twice?.length" class="clu__note">{{ t('clusters.page.twice', { hosts: c.twice.join(', ') }, c.twice.length) }}</p>
      <ClusterTroubles v-if="c.troubles.length" :items="c.troubles" :kind="kind" />

      <div class="clu__tabs"><UiSegmented v-model="tab" :options="tabs" size="sm" :label="t('services.page.sections')" /></div>

      <template v-if="tab === 'summary'">
        <PageSplit :fill="short">
          <TimelinePanel v-if="groups.length" :groups="groups" :states="states" :state-title="states[0]?.name" :points="points" @containers="tab = 'nodes'" />
          <p v-else class="clu__none">{{ t('clusters.page.noCharts') }}</p>
          <template #side>
            <EventsCard :events="events" :empty="t('containers.page.noEvents')" />
            <LinksCard :title="say(kind, 'page.nodes')" :items="near" />
            <FactsCard :facts="facts" />
          </template>
        </PageSplit>
        <SelectionBar v-if="groups.length" :points="points" :query="{}" />
      </template>
      <ClusterNodes v-else-if="tab === 'nodes'" :nodes="c.nodes" :kind="kind" />
      <ClusterServices v-else-if="tab === 'services'" :services="services" :kind="kind" />
      <ClusterVolumes v-else :volumes="volumes" />
    </div>
  </template>

  <ConnectCluster v-if="clustersOn" v-model:open="adding" />
  <UiModal :open="!!asking" :width="440" :label="t('clusters.page.rename')" @update:open="(v) => !v && (asking = '')">
    <form v-if="c" class="clu__ask" @submit.prevent="confirm">
      <h2>{{ asking === 'rename' ? t('clusters.page.rename') : t('clusters.page.forgetTitle', { name: c.name }) }}</h2>
      <template v-if="asking === 'rename'">
        <input v-model="name" maxlength="60" :aria-label="t('dashboards.form.name')" autofocus />
        <p>{{ t('clusters.page.renameHint') }}</p>
      </template>
      <p v-else>{{ t('clusters.page.forgetText') }}</p>
      <p v-if="error" class="is-crit" role="alert">{{ error }}</p>
      <footer>
        <UiButton variant="ghost" @click="asking = ''">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" type="submit" :disabled="busy || (asking === 'rename' && !name.trim())">{{ asking === 'rename' ? t('common.save') : t('clusters.page.forget') }}</UiButton>
      </footer>
    </form>
  </UiModal>
</template>

<style scoped>
.clu {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.clu__failed {
  padding: 16px clamp(28px, 3vw, 56px) 0;
  font-size: 13px;
  color: var(--status-crit);
}

.clu--missing {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  max-width: 560px;
  padding-top: 64px;
}

.clu__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
}

.clu__head > div:first-child {
  min-width: 0;
}

.clu__title {
  display: flex;
  align-items: center;
  gap: 10px;
}

.clu h1 {
  min-width: 0;
  font-size: 26px;
  font-weight: 500;
  letter-spacing: -0.5px;
  overflow-wrap: anywhere;
}

.clu__head p {
  margin-top: 6px;
  font-size: 14.5px;
}

.clu__head ul {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 18px;
  margin-top: 8px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.clu__head li {
  display: flex;
  align-items: center;
  gap: 7px;
}

.clu__menu {
  display: flex;
  flex-direction: column;
}

.clu__menu button {
  display: flex;
  align-items: center;
  gap: 9px;
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
}

.clu__menu button:hover {
  background: var(--hover-bg);
}

.clu__menu svg {
  color: var(--color-slate-gray);
}

.is-danger,
.is-danger svg {
  color: var(--status-crit);
}

.clu__note {
  margin-bottom: 12px;
  padding: 12px 16px;
  border-radius: 14px;
  font-size: 13.5px;
  line-height: 1.5;
  background: var(--warn-bg);
}

.clu__note.is-crit {
  background: var(--crit-bg);
}

.clu__tabs {
  margin: 18px 0 14px;
  overflow-x: auto;
  scrollbar-width: none;
}

.clu__none {
  padding: 18px 16px;
  border-radius: var(--radius-card);
  font-size: 13.5px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

.clu__ask {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 22px 24px 18px;
  font-size: 13.5px;
  line-height: 1.5;
}

.clu__ask h2 {
  font-size: 17px;
  font-weight: 500;
}

.clu__ask p {
  color: var(--color-slate-gray);
}

.clu__ask .is-crit {
  color: var(--status-crit);
}

.clu__ask input {
  height: 38px;
  padding: 0 12px;
  border: 0;
  border-radius: 10px;
  outline: none;
  font: inherit;
  background: var(--surface-card-mist);
}

.clu__ask input:focus {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.clu__ask footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}


@media (max-width: 639.98px) {
  .clu {
    padding: 18px 14px 72px;
  }
}
</style>
