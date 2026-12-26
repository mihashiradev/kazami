<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Plug, ScrollText } from 'lucide-vue-next'
import { Controls } from '@backend/controls'
import { ConnectModal, join, split, unlink, useServicePage } from '@backend/services'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import SelectionBar from '@/components/charts/SelectionBar.vue'
import FleetContainersTable from '@/components/containers/FleetContainersTable.vue'
import LogViewer from '@/components/hosts/LogViewer.vue'
import PageSplit from '@/components/aside/PageSplit.vue'
import TimelinePanel from '@/components/charts/TimelinePanel.vue'
import ServiceAside from '@/components/services/ServiceAside.vue'
import LinkModal from '@/components/services/LinkModal.vue'
import ServiceErrors from '@/components/services/ServiceErrors.vue'
import ServiceLinks from '@/components/services/ServiceLinks.vue'
import { useAction } from '@/composables/useAction'
import { provideCrosshair } from '@/composables/useCrosshair'
import { provideTimeSelection } from '@/composables/useTimeSelection'
import { sortContainers } from '@/lib/containerRows'
import { timeAgo } from '@/lib/format'
import { iconOf, typeLabel } from '@/lib/services'
import { t } from '@/i18n'

// Service page: how the program is doing as a whole, what it consists of and what is known about it.
// Without connected metrics it shows everything the agent provides; with them, also charts for the program type
const route = useRoute()
const router = useRouter()
provideCrosshair()
provideTimeSelection()

const { state, failed, renamed, s, twins, canJoin, canLink, hosts, sources, drawn, lanes, states, incident, events, frequent, logQuery, neighbours, rules, setRule, points } = useServicePage(() => route.params.id)
// Merged or split while the page was closed: old links lead to the new address
watch(renamed, (id) => id && router.replace({ params: { id }, query: route.query }))
const crumbs = [{ label: t('services.list.title'), to: '/services' }]

const tabs = computed(() => [
  { value: 'summary', label: t('services.page.tabSummary') },
  // A single container is visible anyway, in "Made of"
  ...(s.value.total > 1 ? [{ value: 'containers', label: t(s.value.origin === 'otlp' ? 'services.page.tabInstances' : 'services.page.tabContainers', { n: s.value.total }) }] : []),
  { value: 'logs', label: t('services.page.tabLogs') },
  ...(rules.value ? [{ value: 'rules', label: t('services.page.tabRules', { n: rules.value.length }) }] : []),
])
const tab = computed({
  get: () => (tabs.value.some((x) => x.value === route.query.tab) ? route.query.tab : 'summary'),
  set: (v) => router.replace({ query: { ...route.query, tab: v === 'summary' ? undefined : v } }),
})

// What is wrong, if there is no separate alert about it
const ISSUE = { restarting: 'containers.page.issueRestarting', exited: 'containers.page.issueExited', unhealthy: 'containers.page.issueUnhealthy' }
const issue = computed(() => {
  const c = s.value.alerts.length ? null : s.value.containers.find((x) => ISSUE[x.stateKey] && x.reason)
  return c && { title: t(ISSUE[c.stateKey]), text: [s.value.total > 1 && c.host, c.reason, timeAgo(c.sinceMin)].filter(Boolean).join(' · '), tone: c.state.dot }
})
const critical = computed(() => [...s.value.alerts, ...s.value.hostAlerts].some((a) => a.severity === 'critical') || issue.value?.tone === 'crit')

const sort = ref({ key: 'attention', dir: 'desc' })
const containerGroups = computed(() => [{ key: 'all', label: null, rows: sortContainers(s.value.containers, sort.value) }])

// Logs are of one container: open the one in trouble first
const picked = ref('')
const container = computed(() => s.value.containers.find((c) => c.id === picked.value) ?? sortContainers(s.value.containers, { key: 'attention', dir: 'desc' })[0])
const containerOptions = computed(() => s.value.containers.map((c) => ({ value: c.id, label: `${c.host} · ${c.name}` })))
watch(() => route.params.id, () => (picked.value = ''))

// Few charts, the details on the right are taller: even out the columns so that no hole is left on the left
const short = computed(() => lanes.value.reduce((n, g) => n + g.lanes.length, 0) < 5)

const connecting = ref(false)
const allOn = computed(() => rules.value.every((r) => r.on))
const enableAll = () => rules.value.forEach((r) => setRule(r.key, true))

const { busy, error, run } = useAction()
const linking = ref(false)
async function regroup() {
  const id = await run(() => (s.value.joined ? split(s.value) : join(s.value)))
  if (id) router.replace(`/services/${id}`)
}
</script>

<template>
  <PageTopBar :title="s?.name ?? t('services.page.fallbackTitle')" :crumbs="crumbs">
    <Controls class="hide-sm" />
  </PageTopBar>

  <p v-if="failed" class="svc-failed" role="alert">{{ failed }}</p>
  <div v-if="state === 'missing'" class="svc svc--missing">
    <h1>{{ t('services.page.notFound') }}</h1>
    <p>{{ t('services.page.notFoundText') }}</p>
    <UiButton as="RouterLink" to="/services" variant="primary">{{ t('services.page.allServices') }}</UiButton>
  </div>

  <div v-else-if="s && state === 'ready'" :key="s.id" class="svc">
    <header class="svc__head">
      <div class="svc__title">
        <UiStatusDot :status="s.dot" />
        <h1>{{ s.name }}</h1>
        <UiBadge :tone="s.tone">{{ s.label }}</UiBadge>
        <span v-if="s.total > 1" class="svc__count tnum">{{ s.origin === 'otlp' ? t('services.instancesN', s.total) : t('services.containersOf', { n: s.running, total: s.total }) }}</span>
      </div>
      <ul class="svc__facts">
        <li><UiLetterBadge :letter="s.project.letter" :tint="s.project.tint" size="xs" />{{ s.project.name }}</li>
        <li><component :is="iconOf(s)" :size="14" />{{ [typeLabel(s), s.type && s.versions.join(', ')].filter(Boolean).join(' ') }}</li>
        <li v-if="s.stack">{{ s.stack }}</li>
        <li v-if="s.origin !== 'container'">{{ t(`services.origin.${s.origin}`) }}</li>
      </ul>
    </header>

    <ul v-if="s.alerts.length || s.hostAlerts.length || issue" class="svc__alerts" :class="{ 'is-crit': critical }">
      <li v-if="issue"><UiStatusDot :status="issue.tone" /><span><b>{{ issue.title }}</b> · {{ issue.text }}</span></li>
      <li v-for="a in s.alerts" :key="a.id"><UiStatusDot :status="a.severity === 'critical' ? 'crit' : 'warn'" /><span><b>{{ a.name }}</b> · {{ [a.value, s.reason, timeAgo(a.sinceMin)].filter(Boolean).join(' · ') }}</span></li>
      <li v-for="a in s.hostAlerts" :key="a.id">
        <UiStatusDot :status="a.severity === 'critical' ? 'crit' : 'warn'" />
        <RouterLink :to="`/hosts/${a.host}`">{{ t('services.page.onHost', { host: a.host, alert: a.name, value: a.value }) }}</RouterLink>
      </li>
    </ul>

    <UiSegmented v-model="tab" :options="tabs" size="sm" :label="t('services.page.sections')" class="svc__tabs" />

    <template v-if="tab === 'summary'">
      <section v-if="ConnectModal && s.metrics === 'off'" class="svc__offer">
        <div>
          <h2>{{ t('services.offer.title', { type: typeLabel(s) }) }}</h2>
          <p>{{ t('services.offer.text') }}</p>
        </div>
        <UiButton variant="primary" @click="connecting = true"><Plug />{{ t('services.offer.action') }}</UiButton>
      </section>

      <PageSplit :fill="short">
        <TimelinePanel v-if="lanes.length || states.length" :groups="lanes" :states="states" :incident="incident" :points="points" @containers="tab = 'containers'" />
        <p v-else-if="drawn" class="svc__none">{{ t(s.origin === 'otlp' ? 'services.page.noRequests' : 'services.page.noCharts') }}</p>
        <ServiceErrors v-if="frequent" :lines="frequent" :query="logQuery" />
        <template #side>
          <ServiceAside :service="s" :events="events" :neighbours="neighbours">
            <ServiceLinks :service="s" :hosts="hosts" :sources="sources" :can-link="canLink" @containers="tab = 'containers'" @link="linking = true" @unlink="run(() => unlink($event))" />
            <p v-if="twins || s.joined" class="svc__same">
              {{ s.joined ? t('services.page.joined', s.hosts.length) : t('services.page.twins', twins) }}
              <UiButton v-if="canJoin" variant="ghost" size="sm" :disabled="busy" @click="regroup">{{ s.joined ? t('services.page.split') : t('services.page.join') }}</UiButton>
            </p>
            <p v-if="error" class="svc__error" role="alert">{{ error }}</p>
          </ServiceAside>
        </template>
      </PageSplit>
      <SelectionBar :points="points" :query="logQuery" />
    </template>

    <section v-else-if="tab === 'containers'">
      <FleetContainersTable v-if="s.containers.length" v-model:sort="sort" :groups="containerGroups" />
      <template v-else>
        <p class="svc__note">{{ t('services.page.instances') }}</p>
        <ul v-if="s.instances" class="svc__rows">
          <li v-for="i in s.instances" :key="i.name"><b>{{ i.name }}</b><span class="tnum">{{ i.version }}</span></li>
        </ul>
      </template>
    </section>

    <section v-else-if="tab === 'logs'">
      <template v-if="container">
        <label v-if="s.containers.length > 1" class="svc__pick"><span>{{ t('services.page.logsOf') }}</span><UiSelect :model-value="container.id" :options="containerOptions" size="sm" @update:model-value="picked = $event" /></label>
        <LogViewer :key="container.id" :container="container" :live="points.live.value" />
      </template>
      <template v-else>
        <p class="svc__note">{{ t('services.page.logsElsewhere') }}</p>
        <UiButton as="RouterLink" variant="ghost" :to="{ path: '/logs', query: logQuery }"><ScrollText />{{ t('services.page.openLogs') }}</UiButton>
      </template>
    </section>

    <section v-else>
      <div class="svc__ruleshead">
        <p class="svc__note">{{ t('services.rules.intro', { project: s.project.name }) }}</p>
        <UiButton variant="ghost" size="sm" :disabled="allOn" @click="enableAll">{{ allOn ? t('services.rules.allOn') : t('services.rules.enableAll') }}</UiButton>
      </div>
      <ul class="svc__rows">
        <li v-for="r in rules" :key="r.key">
          <UiSwitch :model-value="r.on" @update:model-value="setRule(r.key, $event)">{{ r.name }}</UiSwitch>
          <UiBadge :tone="r.severity === 'critical' ? 'crit' : 'warn'">{{ t(`services.rules.${r.severity}`) }}</UiBadge>
        </li>
      </ul>
      <p v-if="s.metrics === 'off'" class="svc__note">{{ t('services.rules.more', { type: typeLabel(s) }) }}</p>
    </section>

    <ConnectModal v-if="ConnectModal" v-model:open="connecting" :service="s" />
    <LinkModal v-if="s.origin === 'otlp'" v-model:open="linking" :service="s" />
  </div>
</template>

<style scoped>
.svc {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.svc-failed,
.svc__error {
  color: var(--crit-text);
}

.svc-failed {
  padding: 20px clamp(28px, 3vw, 56px) 0;
}

.svc__error {
  padding: 6px 10px;
  font-size: 13px;
}

.svc__none {
  padding: 28px 24px;
  border-radius: var(--radius-card);
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

.svc--missing {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  padding-top: 64px;
}

.svc--missing h1 {
  font-size: 24px;
  font-weight: 500;
}

.svc--missing p {
  color: var(--color-slate-gray);
}

.svc__head {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-bottom: 18px;
}

.svc__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
}

.svc__title h1 {
  min-width: 0;
  font-size: 26px;
  font-weight: 500;
  letter-spacing: -0.5px;
  overflow-wrap: anywhere;
}

.svc__count {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.svc__same {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
  margin: 10px 0 0;
  padding: 12px 10px 6px;
  border-top: 1px solid var(--line);
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.svc__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 18px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.svc__facts li {
  display: flex;
  align-items: center;
  gap: 7px;
}

.svc__alerts {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 16px;
  padding: 12px 16px;
  border-radius: 14px;
  font-size: 13.5px;
  color: var(--warn-text);
  background: color-mix(in srgb, var(--status-warn) 10%, transparent);
}

.svc__alerts.is-crit {
  color: var(--crit-text);
  background: color-mix(in srgb, var(--status-crit) 8%, transparent);
}

.svc__alerts li {
  display: flex;
  align-items: center;
  gap: 10px;
}

.svc__alerts b {
  font-weight: 500;
}

.svc__alerts a {
  text-decoration: underline;
  text-decoration-color: color-mix(in srgb, currentColor 35%, transparent);
  text-underline-offset: 3px;
}

.svc__tabs {
  margin-bottom: 20px;
}

.svc h2 {
  font-size: 15px;
  font-weight: 500;
}

.svc__offer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px 28px;
  margin-bottom: 12px;
  padding: 18px 20px;
  border-radius: var(--radius-card);
  box-shadow: inset 0 0 0 1px var(--line-strong);
}

.svc__offer > div {
  flex: 1 1 360px;
}

.svc__offer p,
.svc__note {
  max-width: 720px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.svc__offer p {
  margin-top: 5px;
}

.svc__note {
  margin-bottom: 14px;
}

.svc__pick {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.svc__ruleshead {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0 24px;
}

.svc__rows {
  margin-bottom: 14px;
  padding: 4px 16px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.svc__rows li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 46px;
  font-size: 13.5px;
}

.svc__rows li + li {
  border-top: 1px solid var(--line);
}

.svc__rows b {
  font-weight: 500;
}

@media (max-width: 1023.98px) {
  .svc {
    padding: 24px 28px 72px;
  }
}

@media (max-width: 639.98px) {
  .svc {
    padding: 18px 14px 64px;
  }
}
</style>
