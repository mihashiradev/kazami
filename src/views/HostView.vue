<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Boxes, Server, TriangleAlert } from 'lucide-vue-next'
import { Controls } from '@backend/controls'
import { useHostPage } from '@backend/hostPage'
import { clusterOfHost, useClusters } from '@backend/clusters'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiTag from '@/components/ui/UiTag.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiButton from '@/components/ui/UiButton.vue'
import EventsCard from '@/components/aside/EventsCard.vue'
import FactsCard from '@/components/aside/FactsCard.vue'
import LinksCard from '@/components/aside/LinksCard.vue'
import PageSplit from '@/components/aside/PageSplit.vue'
import ProcessLane from '@/components/charts/ProcessLane.vue'
import TimelinePanel from '@/components/charts/TimelinePanel.vue'
import ContainersTable from '@/components/hosts/ContainersTable.vue'
import HostLogsCard from '@/components/hosts/HostLogsCard.vue'
import HostLogsModal from '@/components/hosts/HostLogsModal.vue'
import HostManage from '@/components/hosts/HostManage.vue'
import StorageCard from '@/components/hosts/StorageCard.vue'
import TopContainers from '@/components/hosts/TopContainers.vue'
import { provideCrosshair } from '@/composables/useCrosshair'
import { provideTimeSelection } from '@/composables/useTimeSelection'
import SelectionBar from '@/components/charts/SelectionBar.vue'
import { nodeState, roleText } from '@/lib/clusters'
import { hostEvents, uptimeText } from '@/lib/hostRows'
import { hostGroups, logsLane, presence, stateParts } from '@/lib/lanes'
import { typeLabel } from '@/lib/services'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

const route = useRoute()
const router = useRouter()
provideCrosshair()
provideTimeSelection()

const { state, failed, renamed, row, points, sections, logs, storage, containers, services, alerts, logSettings, manage } = useHostPage(() => route.params.id)
const host = computed(() => row.value?.host)
const project = computed(() => row.value?.project)
useClusters()
// Role in the cluster; the state only if something is wrong with it
const cluster = computed(() => {
  const c = host.value && clusterOfHost(host.value.id)
  return c && { ...c, note: [roleText(c.node, c.kind), nodeState(c.node, c.kind).tone !== 'ok' && nodeState(c.node, c.kind).label].filter(Boolean).join(', ') }
})
// A link with the old host name opens it under the new one
watch(renamed, (name) => name && router.replace({ params: { ...route.params, id: name } }))

const status = computed(() => {
  const h = host.value
  if (!h.online) return { tone: 'crit', label: t('hosts.host.offline', { min: h.silentMin }) }
  if (alerts.value.length) return { tone: 'crit', label: t('hosts.alerts', alerts.value.length) }
  if (row.value.ctrDown || row.value.notes.length) return { tone: 'warn', label: t('hosts.host.hasProblems') }
  return { tone: 'ok', label: t('hosts.host.healthy') }
})

const groups = computed(() => [...hostGroups(sections.value, host.value), ...(logs.value ? [{ key: 'logs', lanes: [logsLane(logs.value)] }] : [])])
// The connection follows whether data was coming in: past interruptions are visible too
const incident = computed(() => (host.value.online ? null : { at: Date.now() - host.value.silentMin * 60_000, tone: 'crit' }))
const states = computed(() => (sections.value.length ? [{ id: host.value.id, name: host.value.id, label: status.value.label, parts: stateParts(presence(sections.value.flatMap((s) => s.charts)), points, incident.value) }] : []))

const events = computed(() => hostEvents(host.value, alerts.value, containers.value))
const facts = computed(() => {
  const h = host.value
  const f = (key, value, extra) => ({ key: t(`hosts.host.facts.${key}`), value, ...extra })
  return [
    f('cpu', [`${h.cores} vCPU`, h.cpu].filter(Boolean).join(' · ')),
    f('ram', t('hosts.unit.gbN', { n: h.ramGb })),
    { key: 'IP', value: h.ip, mono: true, copy: h.ip !== '—' },
    ...(h.kernel ? [f('kernel', h.kernel, { mono: true })] : []),
    // On a Kubernetes node containers are not run by Docker: "containerd 2.1.0"
    ...(h.docker ? [{ key: /^\d/.test(h.docker) ? 'Docker' : h.docker.split(' ')[0], value: h.docker.split(' ').at(-1), mono: true }] : []),
    f('uptime', uptimeText(h)),
    f('agent', h.agent, { mono: true }),
    ...(h.actions ? [f('control', t('hosts.host.facts.controlOn'))] : []),
  ]
})
const near = computed(() =>
  (services?.value ?? []).map((x) => ({
    id: x.id, to: `/services/${x.id}`, dot: x.dot, name: x.name,
    note: x.total > 1 ? t('services.host.containersHere', { n: x.containers.filter((c) => c.host === host.value.id).length || 1, total: x.total }) : typeLabel(x),
  })),
)

// ─── Section navigation: a click scrolls, scrolling highlights ───
const NAV = computed(() => [
  ...sections.value.map((s) => ({ value: s.id, label: s.title })),
  { value: 'containers', label: t('hosts.host.navContainers', { n: containers.value.length }) },
])
const active = ref('cpu')
// While a click scroll is in progress, leave the highlight alone, otherwise it "runs" through the sections
let locked = false
let unlockTimer
const unlock = () => {
  locked = false
  clearTimeout(unlockTimer)
}

function goTo(id) {
  active.value = id
  locked = true
  clearTimeout(unlockTimer)
  unlockTimer = setTimeout(unlock, 2500)
  document.getElementById(`sec-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

// The active section is the last one whose heading has already gone under the navigation bar.
// At the very bottom of the page it is the last section, even if it is short.
let frame = 0
function spy(e) {
  if (locked || frame) return
  frame = requestAnimationFrame(() => {
    frame = 0
    const els = [...document.querySelectorAll('.host-page [data-sec]')]
    if (!els.length) return
    const scroller = e?.target instanceof Element ? e.target : document.scrollingElement
    // Scrolling inside nested blocks (the navigation itself, for example) does not count
    if (!scroller.contains(els[0])) return
    const atEnd = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 8
    const passed = els.filter((el) => el.getBoundingClientRect().top <= 140)
    const el = atEnd ? els.at(-1) : passed.at(-1) ?? els[0]
    active.value = el.dataset.sec
  })
}

// scroll and scrollend do not bubble, so we listen for them in the capture phase
onMounted(() => {
  window.addEventListener('scroll', spy, { capture: true, passive: true })
  window.addEventListener('scrollend', unlock, true)
})
onBeforeUnmount(() => {
  cancelAnimationFrame(frame)
  clearTimeout(unlockTimer)
  window.removeEventListener('scroll', spy, true)
  window.removeEventListener('scrollend', unlock, true)
})

const logsOpen = ref(false)

// The host was removed: go back to the list
const removed = () => nextTick(() => router.push('/hosts'))

const crumbs = [{ label: t('hosts.list.title'), to: '/hosts' }]
</script>

<template>
  <PageTopBar :title="host?.id ?? t('hosts.host.fallbackTitle')" :crumbs="crumbs">
    <Controls class="hide-sm" />
    <HostManage v-if="host && manage" :api="manage" :project="host.project" @removed="removed" @logs="logsOpen = true" />
  </PageTopBar>

  <p v-if="failed" class="host-failed" role="alert">{{ failed }}</p>
  <div v-if="state === 'missing'" class="host-page host-page--missing">
    <h1>{{ t('hosts.host.notFound') }}</h1>
    <p>{{ t('hosts.host.notFoundText', { id: route.params.id }) }}</p>
    <UiButton as="RouterLink" to="/hosts" variant="primary">{{ t('hosts.host.allHosts') }}</UiButton>
  </div>

  <div v-else-if="host" :key="host.id" class="host-page">
    <header class="host-head">
      <div class="host-head__title">
        <UiStatusDot :status="row.status" />
        <h1>{{ host.id }}</h1>
        <UiBadge :tone="status.tone">{{ status.label }}</UiBadge>
      </div>
      <ul class="host-head__facts">
        <li>
          <UiLetterBadge :letter="project.letter" :tint="project.tint" size="xs" />
          {{ project.name }}
        </li>
        <li><Server :size="14" />{{ host.os }} · {{ host.arch }}</li>
        <li v-if="cluster"><Boxes :size="14" /><RouterLink :to="`/clusters/${cluster.id}`" class="host-head__cluster">{{ cluster.name }}</RouterLink>{{ cluster.note }}</li>
        <li v-if="host.tags?.length" class="host-head__tags"><UiTag v-for="tag in host.tags" :key="tag" :tag="tag" /></li>
      </ul>
    </header>

    <div v-if="!host.online" class="host-banner">
      {{ t('hosts.host.silentBanner', { min: host.silentMin }) }}
    </div>
    <ul v-if="row.notes.length" class="host-notes">
      <li v-for="n in row.notes" :key="n"><TriangleAlert :size="14" />{{ n }}</li>
    </ul>
    <ul v-if="host.online && alerts.length" class="host-alerts">
      <li v-for="a in alerts" :key="a.id">
        <UiStatusDot :status="a.severity === 'critical' ? 'crit' : 'warn'" />
        <span><b>{{ a.name }}</b> · {{ a.value }} · {{ timeAgo(a.sinceMin) }}</span>
      </li>
    </ul>

    <nav class="host-nav" :aria-label="t('hosts.host.sections')">
      <UiSegmented :model-value="active" :options="NAV" size="sm" :label="t('hosts.host.sections')" @update:model-value="goTo" />
    </nav>

    <PageSplit>
      <TimelinePanel v-if="sections.length" :groups="groups" :states="states" :state-title="t('hosts.host.link')" :incident="incident" :points="points">
        <template #after-mem><ProcessLane :host="host.id" :points="points" :until="incident?.at" /></template>
      </TimelinePanel>
      <p v-else-if="state === 'ready'" class="host-page__none">{{ t('hosts.host.noCharts') }}</p>
      <template #side>
        <EventsCard :events="events" :empty="t('hosts.host.event.noEvents')" />
        <TopContainers v-if="containers.some((c) => c.cpuNow != null)" :containers="containers" />
        <StorageCard v-if="storage.length" :items="storage" />
        <HostLogsCard v-if="logSettings" :host="host.id" :logs="logSettings" @edit="logsOpen = true" />
        <LinksCard v-if="near.length" :title="t('services.host.title')" :items="near" />
        <FactsCard :facts="facts" />
      </template>
    </PageSplit>

    <HostLogsModal v-if="logSettings?.canEdit" v-model:open="logsOpen" :host="host.id" :logs="logSettings" />
    <SelectionBar v-if="sections.length" :points="points" :query="{ host: host.id }" />

    <section id="sec-containers" class="host-sec" data-sec="containers">
      <h2>
        {{ t('hosts.host.containers') }}
        <span class="tnum">{{ t('hosts.host.containersRunning', { running: host.containers.running, total: host.containers.total }) }}</span>
      </h2>
      <ContainersTable :containers="containers" />
    </section>
  </div>
</template>

<style scoped>
.host-failed {
  padding: 16px clamp(28px, 3vw, 56px) 0;
  font-size: 13px;
  color: var(--status-crit);
}

.host-notes {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px 16px;
  margin: 0 0 16px;
  font-size: 13px;
  list-style: none;
  background: var(--warn-bg);
  border-radius: 14px;
}

.host-notes li {
  display: flex;
  gap: 8px;
  align-items: baseline;
  overflow-wrap: anywhere;
}

.host-notes svg {
  flex: none;
  color: var(--warn-mid);
  transform: translateY(2px);
}

.host-head__cluster {
  color: var(--color-ink-black);
  text-decoration: underline;
  text-decoration-color: var(--color-smoke-gray);
  text-underline-offset: 3px;
}

.host-page__none {
  padding: 18px 16px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  font-size: 13.5px;
  color: var(--color-slate-gray);
}

.host-page {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.host-page--missing {
  max-width: 560px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  padding-top: 64px;
}

.host-page--missing h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 36px;
  font-weight: 400;
}

.host-page--missing p {
  margin-bottom: 12px;
  color: var(--color-slate-gray);
}

.host-head {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-bottom: 22px;
}

.host-head__title {
  display: flex;
  align-items: center;
  gap: 10px;
}

.host-head__title h1 {
  min-width: 0;
  font-size: 26px;
  font-weight: 500;
  letter-spacing: -0.5px;
  overflow-wrap: anywhere;
}

.host-head__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 18px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.host-head__facts li {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}

.host-head__facts svg {
  color: var(--color-ash-gray);
}

.host-head__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.host-banner {
  margin-bottom: 18px;
  padding: 12px 16px;
  border-radius: 14px;
  font-size: 13.5px;
  color: var(--crit-text);
  background: rgb(204 74 54 / 0.08);
}

.host-alerts {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 18px;
  padding: 12px 16px;
  border-radius: 14px;
  background: var(--peach-bg, #fdf1ea);
  font-size: 13.5px;
}

.host-alerts b {
  font-weight: 500;
}

.host-alerts li {
  display: flex;
  align-items: center;
  gap: 10px;
}

/* The navigation sticks under the top bar */
.host-nav {
  position: sticky;
  top: 56px;
  z-index: 5;
  margin: 0 -8px 8px;
  padding: 10px 8px;
  background: linear-gradient(var(--color-paper-white) 75%, transparent);
}

.host-sec {
  scroll-margin-top: 120px;
  padding-top: 26px;
}

.host-sec h2 {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-bottom: 12px;
  font-size: 17px;
  font-weight: 500;
}

.host-sec h2 span {
  font-size: 13px;
  font-weight: 400;
  color: var(--color-ash-gray);
}

@media (max-width: 1023.98px) {
  .host-page {
    padding: 24px 28px 72px;
  }
}

@media (max-width: 639.98px) {
  .host-page {
    padding: 18px 14px 64px;
  }

  .host-head__title h1 {
    font-size: 22px;
  }
}
</style>
