<script setup>
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Controls } from '@backend/controls'
import { useContainerPage } from '@backend/hostPage'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import EventsCard from '@/components/aside/EventsCard.vue'
import FactsCard from '@/components/aside/FactsCard.vue'
import PageSplit from '@/components/aside/PageSplit.vue'
import ProcessLane from '@/components/charts/ProcessLane.vue'
import TimelinePanel from '@/components/charts/TimelinePanel.vue'
import LogViewer from '@/components/hosts/LogViewer.vue'
import ContainerActions from '@/components/containers/ContainerActions.vue'
import { provideCrosshair } from '@/composables/useCrosshair'
import { provideTimeSelection } from '@/composables/useTimeSelection'
import SelectionBar from '@/components/charts/SelectionBar.vue'
import { bytesMb, duration, num } from '@/lib/format'
import { containerLanes, logsLane, presence, stateParts } from '@/lib/lanes'
import { t } from '@/i18n'

const route = useRoute()
const router = useRouter()
provideCrosshair()
provideTimeSelection()

const { state: page, failed, renamed, host, c, points, charts, logs, incident, events, act } = useContainerPage(
  () => route.params.id,
  () => route.params.name,
)
watch(renamed, (id) => id && router.replace({ params: { ...route.params, id } }))
const state = computed(() => c.value.state)

const groups = computed(() =>
  [
    { key: 'resources', title: t('services.page.resources'), lanes: containerLanes(charts.value, c.value, host.value.cores) },
    { key: 'logs', lanes: logs.value ? [logsLane(logs.value)] : [] },
  ].filter((g) => g.lanes.length),
)
// A pod has no disk chart: even out the columns so that no hole is left on the left
const short = computed(() => groups.value.reduce((n, g) => n + g.lanes.length, 0) < 5)
// The bar follows whether data was coming in: the container could have stopped before the current failure too
const states = computed(() => (charts.value.length ? [{ id: c.value.id, name: c.value.name, label: state.value.label, parts: stateParts(presence(charts.value), points, incident.value) }] : []))
const sinceMin = computed(() => (incident.value ? Math.max(0, Math.round((Date.now() - incident.value.at) / 60_000)) : null))

// Stack and service. In Swarm a container name is a slot in a service, so we say who manages it
const origin = computed(() => [c.value.compose, c.value.service].filter(Boolean).join(' / '))
// Why there are no buttons although the right is there. Without the right or a connection there is nothing to explain
const control = computed(() =>
  ['agent', 'swarm', 'kubernetes', 'label'].includes(c.value.blocked)
    ? [{ key: t('containers.control.title'), value: t(`containers.control.blocked.${c.value.blocked}`), to: `/help/hosts#${t('containers.control.anchor')}` }]
    : [],
)

const details = computed(() => {
  const ctr = c.value
  return [
    ctr.pod ? { key: 'Pod', value: ctr.pod, mono: true, copy: true } : { key: 'ID', value: ctr.cid, mono: true, copy: true },
    { key: t('containers.page.image'), value: ctr.image, mono: true, copy: true },
    { key: ctr.pod ? 'Namespace' : ctr.swarm ? 'Swarm' : 'Compose', value: (ctr.pod ? ctr.compose : origin.value) || '—' },
    ...(ctr.serviceId ? [{ key: t('services.open'), value: ctr.service || ctr.name, to: `/services/${ctr.serviceId}` }] : []),
    // The hub knows the limit while the container is running; without a limit the response has all of the host memory
    ...(ctr.memLimitMb ? [{ key: t('services.page.memLimit'), value: ctr.memLimitMb < host.value.ramGb * 1024 * 0.95 ? bytesMb(ctr.memLimitMb) : t('services.page.noLimit') }] : []),
    ...(ctr.restarts ? [{ key: t('containers.page.restarts'), value: t('containers.page.restartsN', { n: num(ctr.restarts) }) }] : []),
    { key: t('containers.page.network'), value: ctr.network, mono: true },
    { key: t('containers.page.ports'), value: ctr.ports.length ? ctr.ports.join(', ') : t('containers.page.notPublished'), mono: !!ctr.ports.length },
    { key: 'Restart policy', value: ctr.swarm ? 'Swarm' : ctr.restartPolicy, mono: !ctr.swarm },
    { key: 'Healthcheck', value: ctr.health === 'unhealthy' ? t('containers.page.failing') : ctr.status === 'running' && ctr.health === 'healthy' ? t('containers.page.passing') : '—' },
    {
      key: { running: t('containers.page.started'), restarting: t('containers.page.failingSince') }[ctr.status] ?? t('containers.page.stoppedAt'),
      value: ctr.startedMin == null ? '—' : t('containers.ago', { v: duration((ctr.status === 'restarting' && sinceMin.value) || ctr.startedMin) }),
    },
    ...control.value,
  ]
})

const crumbs = computed(() => [
  { label: t('hosts.list.title'), to: '/hosts' },
  { label: route.params.id, to: `/hosts/${route.params.id}` },
])
</script>

<template>
  <PageTopBar :title="c?.name ?? t('containers.page.fallbackTitle')" :crumbs="crumbs">
    <Controls class="hide-sm" />
  </PageTopBar>

  <p v-if="failed" class="ctr-failed" role="alert">{{ failed }}</p>
  <div v-if="page === 'missing'" class="ctr-page ctr-page--missing">
    <h1>{{ t('containers.page.notFound') }}</h1>
    <p>{{ t('containers.page.notFoundText', { host: route.params.id, name: route.params.name }) }}</p>
    <UiButton as="RouterLink" :to="host ? `/hosts/${host.id}` : '/hosts'" variant="primary">
      {{ host ? t('containers.page.toHost', { host: host.id }) : t('hosts.host.allHosts') }}
    </UiButton>
  </div>

  <div v-else-if="c" :key="c.id" class="ctr-page">
    <header class="ctr-head">
      <div class="ctr-head__title">
        <UiStatusDot :status="state.dot" />
        <h1>{{ c.name }}</h1>
        <UiBadge :tone="state.tone">{{ state.label }}</UiBadge>
        <ContainerActions v-if="!c.blocked" :c="c" :act="act" class="ctr-head__act" />
      </div>
      <p class="ctr-head__meta">
        <span class="mono">{{ c.image }}</span>
        <i18n-t keypath="containers.page.on" tag="span">
          <template #host><RouterLink :to="`/hosts/${host.id}`" class="ctr-head__link">{{ host.id }}</RouterLink></template>
        </i18n-t>
        <span v-if="origin">{{ c.pod ? 'kubernetes' : c.swarm ? 'swarm' : 'compose' }}: {{ origin }}</span>
      </p>
    </header>

    <p v-if="c.removed" class="ctr-removed">{{ t('containers.page.removed') }}</p>
    <div v-if="c.reason && c.status !== 'stopped' && c.status !== 'unknown'" class="ctr-issue" :class="`is-${state.tone}`">
      <strong>{{ c.status === 'restarting' ? t('containers.page.issueRestarting') : c.status === 'exited' ? t('containers.page.issueExited') : t('containers.page.issueUnhealthy') }}</strong>
      <span>{{ c.reason }}<template v-if="sinceMin != null"> · {{ t('containers.ago', { v: duration(sinceMin) }) }}</template></span>
    </div>

    <PageSplit :fill="short">
      <TimelinePanel v-if="charts.length" :groups="groups" :states="states" :incident="incident" :points="points">
        <template #after-resources><ProcessLane :host="host.id" :container="c.name" :points="points" /></template>
      </TimelinePanel>
      <p v-else-if="page === 'ready'" class="ctr-nocharts">{{ t('containers.page.noCharts') }}</p>
      <template #side>
        <EventsCard :events="events" :empty="t('containers.page.noEvents')" />
        <FactsCard :facts="details" />
      </template>
    </PageSplit>

    <SelectionBar v-if="charts.length" :points="points" :query="{ host: host.id, name: c.name }" />

    <section v-if="points.logs" class="ctr-logs">
      <h2>
        {{ t('containers.page.logs') }}
        <RouterLink :to="{ path: '/logs', query: { host: host.id, name: c.name } }" class="ctr-logs__all">
          {{ t('containers.page.inExplorer') }}
        </RouterLink>
      </h2>
      <LogViewer :key="c.id" :container="c" :live="points.live.value" />
    </section>
  </div>
</template>

<style scoped>
.ctr-failed {
  padding: 16px clamp(28px, 3vw, 56px) 0;
  font-size: 13px;
  color: var(--status-crit);
}

.ctr-removed {
  margin-bottom: 14px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.ctr-page {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.ctr-page--missing {
  max-width: 560px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  padding-top: 64px;
}

.ctr-page--missing h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 36px;
  font-weight: 400;
}

.ctr-page--missing p {
  margin-bottom: 12px;
  color: var(--color-slate-gray);
}

.mono {
  font-family: ui-monospace, 'SF Mono', 'Cascadia Code', Menlo, Consolas, monospace;
  font-size: 0.94em;
}

.ctr-head {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 20px;
}

.ctr-head__title {
  display: flex;
  align-items: center;
  gap: 10px;
}

.ctr-head__title h1 {
  min-width: 0;
  font-size: 26px;
  font-weight: 500;
  letter-spacing: -0.5px;
  overflow-wrap: anywhere;
}

.ctr-head__act {
  margin-left: auto;
}

.ctr-head__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 18px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.ctr-head__link {
  color: var(--color-ink-black);
  text-decoration: underline;
  text-decoration-color: var(--color-smoke-gray);
  text-underline-offset: 3px;
  transition: text-decoration-color 0.15s;
}

.ctr-head__link:hover {
  text-decoration-color: currentColor;
}

.ctr-issue {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  margin-bottom: 18px;
  padding: 12px 16px;
  border-radius: 14px;
  font-size: 13.5px;
}

.ctr-issue strong {
  font-weight: 500;
}

.ctr-issue.is-crit {
  color: var(--crit-text);
  background: rgb(204 74 54 / 0.08);
}

.ctr-issue.is-warn {
  color: var(--warn-text);
  background: rgb(212 137 42 / 0.1);
}

.ctr-nocharts {
  padding: 18px 16px;
  font-size: 13px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
  border-radius: var(--radius-card);
}

.ctr-logs {
  margin-top: 28px;
}

.ctr-logs h2 {
  margin-bottom: 10px;
  font-size: 15px;
  font-weight: 500;
}

@media (max-width: 1023.98px) {
  .ctr-page {
    padding: 24px 28px 72px;
  }
}

@media (max-width: 639.98px) {
  .ctr-page {
    padding: 18px 14px 64px;
  }

  .ctr-head__title {
    flex-wrap: wrap;
  }

  .ctr-head__act {
    flex-basis: 100%;
    margin-left: 0;
  }

  .ctr-head__title h1 {
    font-size: 22px;
  }
}
.ctr-logs__all {
  margin-left: 10px;
  font-size: 12.5px;
  font-weight: 400;
  color: var(--color-slate-gray);
  transition: color 0.15s;
}

.ctr-logs__all:hover {
  color: var(--color-ink-black);
}
</style>
