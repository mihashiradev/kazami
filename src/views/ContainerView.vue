<script setup>
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Controls } from '@backend/controls'
import { useContainerPage } from '@backend/hostPage'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import ChartPanel from '@/components/charts/ChartPanel.vue'
import GaugeTile from '@/components/hosts/GaugeTile.vue'
import LogViewer from '@/components/hosts/LogViewer.vue'
import ContainerActions from '@/components/containers/ContainerActions.vue'
import ContainerEvents from '@/components/containers/ContainerEvents.vue'
import { provideCrosshair } from '@/composables/useCrosshair'
import { provideTimeSelection } from '@/composables/useTimeSelection'
import SelectionBar from '@/components/charts/SelectionBar.vue'
import { bytesMb, duration, lastValue, num } from '@/lib/format'
import { t } from '@/i18n'

const route = useRoute()
const router = useRouter()
provideCrosshair()
provideTimeSelection()

const { state: page, failed, renamed, host, c, points, charts, events, act } = useContainerPage(
  () => route.params.id,
  () => route.params.name,
)
watch(renamed, (id) => id && router.replace({ params: { ...route.params, id } }))
const state = computed(() => c.value.state)
const alive = computed(() => ['running', 'restarting'].includes(c.value.status))

const gauges = computed(() => {
  const ctr = c.value
  const mem = ctr.memNow
  const net = charts.value.find((x) => x.id === 'ctr-net')?.series
  const speed = (i) => num(net?.[i] ? lastValue(net[i].values) : null)
  const memRatio = ctr.memRatio
  const lv = (r, w, k) => (r == null ? 'ok' : r >= k ? 'crit' : r >= w ? 'warn' : 'ok')
  return [
    { key: 'cpu', label: 'CPU', value: num(ctr.cpuNow, 1), unit: '%', ratio: (ctr.cpuNow ?? 0) / 100, sub: t('containers.page.cpuSub', { n: host.value.cores }), level: lv((ctr.cpuNow ?? 0) / 100, 0.6, 0.85) },
    { key: 'mem', label: t('hosts.chart.memory'), value: bytesMb(mem), unit: '', ratio: memRatio ?? 0, sub: t('containers.chart.limit', { v: bytesMb(ctr.memLimitMb) }), level: lv(memRatio, 0.8, 0.95) },
    { key: 'net', label: t('hosts.chart.network'), value: alive.value && net ? `${speed(0)} / ${speed(1)}` : '—', unit: t('hosts.unit.kbps'), ratio: null, sub: t('containers.page.netSub'), level: 'ok' },
    { key: 'restarts', label: t('containers.page.restarts'), value: String(ctr.restarts), unit: '', ratio: null, sub: t('containers.page.restartsHour'), level: ctr.restarts > 2 ? 'crit' : 'ok' },
  ]
})

// Stack and service. In Swarm a container name is a slot in a service, so we say who manages it
const origin = computed(() => [c.value.compose, c.value.service].filter(Boolean).join(' / '))
// Why there are no buttons although the right is there. Without the right or a connection there is nothing to explain
const control = computed(() =>
  ['agent', 'swarm', 'label'].includes(c.value.blocked)
    ? [{ key: t('containers.control.title'), value: t(`containers.control.blocked.${c.value.blocked}`), to: `/help/hosts#${t('containers.control.anchor')}` }]
    : [],
)

const details = computed(() => {
  const ctr = c.value
  return [
    { key: 'ID', value: ctr.cid, mono: true, copy: true },
    { key: t('containers.page.image'), value: ctr.image, mono: true, copy: true },
    { key: ctr.swarm ? 'Swarm' : 'Compose', value: origin.value || '—' },
    ...(ctr.serviceId ? [{ key: t('services.open'), value: ctr.service, to: `/services/${ctr.serviceId}` }] : []),
    { key: t('containers.page.network'), value: ctr.network, mono: true },
    { key: t('containers.page.ports'), value: ctr.ports.length ? ctr.ports.join(', ') : t('containers.page.notPublished'), mono: !!ctr.ports.length },
    { key: 'Restart policy', value: ctr.swarm ? 'Swarm' : ctr.restartPolicy, mono: !ctr.swarm },
    { key: 'Healthcheck', value: ctr.health === 'unhealthy' ? t('containers.page.failing') : ctr.status === 'running' && ctr.health === 'healthy' ? t('containers.page.passing') : '—' },
    {
      key: { running: t('containers.page.started'), restarting: t('containers.page.failingSince') }[ctr.status] ?? t('containers.page.stoppedAt'),
      value: ctr.startedMin == null ? '—' : t('containers.ago', { v: duration(ctr.startedMin) }),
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
        <span v-if="origin">{{ c.swarm ? 'swarm' : 'compose' }}: {{ origin }}</span>
      </p>
    </header>

    <p v-if="c.removed" class="ctr-removed">{{ t('containers.page.removed') }}</p>
    <div v-if="c.reason && c.status !== 'stopped' && c.status !== 'unknown'" class="ctr-issue" :class="`is-${state.tone}`">
      <strong>{{ c.status === 'restarting' ? t('containers.page.issueRestarting') : c.status === 'exited' ? t('containers.page.issueExited') : t('containers.page.issueUnhealthy') }}</strong>
      <span>{{ c.reason }} · {{ t('containers.ago', { v: duration(c.sinceMin) }) }}</span>
    </div>

    <section class="ctr-gauges" :aria-label="t('hosts.host.gaugesAria')">
      <GaugeTile v-for="g in gauges" :key="g.key" v-bind="g" />
    </section>

    <div class="ctr-layout">
      <div class="ctr-charts">
        <ChartPanel v-for="ch in charts" :key="ch.id" :chart="ch" :labels="points.axis.value" :tip-labels="points.tips.value" :height="150" />
        <p v-if="page === 'ready' && !charts.length" class="ctr-nocharts">{{ t('containers.page.noCharts') }}</p>
      </div>

      <aside class="ctr-details" :aria-label="t('containers.page.detailsAria')">
        <h2>{{ t('containers.page.details') }}</h2>
        <dl>
          <div v-for="d in details" :key="d.key" class="ctr-details__row">
            <dt>{{ d.key }}</dt>
            <dd :class="{ mono: d.mono }">
              <RouterLink v-if="d.to" :to="d.to" class="ctr-head__link">{{ d.value }}</RouterLink>
              <span v-else>{{ d.value }}</span>
              <UiCopyButton v-if="d.copy" :text="d.value" compact class="ctr-details__copy" :label="t('hosts.copyField', { name: d.key })" />
            </dd>
          </div>
        </dl>
      </aside>
    </div>

    <SelectionBar v-if="charts.length" :points="points" :query="{ host: host.id, name: c.name }" />

    <ContainerEvents v-if="events" :events="events" />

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

.ctr-gauges {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 12px;
}

.ctr-nocharts {
  grid-column: 1 / -1;
  padding: 18px 16px;
  font-size: 13px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
  border-radius: var(--radius-card);
}

.ctr-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 320px;
  gap: 12px;
  align-items: start;
}

.ctr-charts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.ctr-details {
  padding: 16px 18px 10px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.ctr-details h2,
.ctr-logs h2 {
  margin-bottom: 10px;
  font-size: 15px;
  font-weight: 500;
}

.ctr-details__row {
  display: grid;
  grid-template-columns: 110px minmax(0, 1fr);
  gap: 10px;
  align-items: center;
  min-height: 36px;
  padding-block: 6px;
  font-size: 13px;
}

.ctr-details__row + .ctr-details__row {
  border-top: 1px solid var(--line);
}

.ctr-details__row dt {
  color: var(--color-slate-gray);
}

.ctr-details__row dd {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}

.ctr-details__row dd span {
  min-width: 0;
  overflow-wrap: anywhere;
}

.ctr-details__copy {
  flex: none;
  margin-left: auto;
  color: var(--color-ash-gray);
  background: transparent;
  box-shadow: none;
}

.ctr-details__copy:hover {
  color: var(--color-ink-black);
  background: rgb(var(--tone) / 0.05);
}

.ctr-details__copy.is-done {
  color: var(--status-ok);
}

.ctr-logs {
  margin-top: 28px;
}

@container (min-width: 1700px) {
  .ctr-charts {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}

@container (max-width: 1080px) {
  .ctr-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .ctr-details dl {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: 32px;
  }

  .ctr-details__row:nth-child(2) {
    border-top: 0;
  }
}

@container (max-width: 640px) {
  .ctr-details dl {
    grid-template-columns: minmax(0, 1fr);
  }

  .ctr-details__row:nth-child(2) {
    border-top: 1px solid var(--line);
  }
}

@container (max-width: 760px) {
  .ctr-gauges {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@container (max-width: 640px) {
  .ctr-charts {
    grid-template-columns: minmax(0, 1fr);
  }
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
