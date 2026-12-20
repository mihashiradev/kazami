<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Clock, Cpu, MemoryStick, Network, Server } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import TelemetryControls from '@/components/widgets/TelemetryControls.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiTag from '@/components/ui/UiTag.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiButton from '@/components/ui/UiButton.vue'
import ChartPanel from '@/components/charts/ChartPanel.vue'
import GaugeTile from '@/components/hosts/GaugeTile.vue'
import ContainersTable from '@/components/hosts/ContainersTable.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { provideCrosshair } from '@/composables/useCrosshair'
import { provideTimeSelection } from '@/composables/useTimeSelection'
import SelectionBar from '@/components/charts/SelectionBar.vue'
import { hostById, hostStatus, projectById } from '@/lib/fleet'
import { hostSections } from '@/lib/hostDetail'
import { containersOfHost } from '@/lib/containers'
import { levelOf } from '@/lib/metrics'
import { num, timeAgo } from '@/lib/format'
import { t } from '@/i18n'
import { ALERTS, METRICS } from '@/data/mock'

const route = useRoute()
const tel = useTelemetry()
provideCrosshair()
provideTimeSelection()

const host = computed(() => hostById(route.params.id))
const project = computed(() => host.value && projectById(host.value.project))
const base = computed(() => host.value && tel.state.series[host.value.id])
const sections = computed(() => (host.value ? hostSections(host.value, base.value) : []))
const containers = computed(() => (host.value ? containersOfHost(host.value.id) : []))
const alerts = computed(() => ALERTS.filter((a) => a.host === host.value?.id && a.state === 'firing'))

const value = (key) => tel.hostValue(host.value.id, key)
const metric = (key) => METRICS.find((m) => m.key === key)
const lvl = (key) => (host.value.online ? levelOf(value(key), metric(key), host.value) : 'ok')

const status = computed(() => {
  const h = host.value
  if (!h.online) return { tone: 'crit', label: t('hosts.host.offline', { min: h.silentMin }) }
  if (alerts.value.length) return { tone: 'crit', label: t('hosts.alerts', alerts.value.length) }
  if (h.containers.running < h.containers.total) return { tone: 'warn', label: t('hosts.host.hasProblems') }
  return { tone: 'ok', label: t('hosts.host.healthy') }
})

const gauges = computed(() => {
  const h = host.value
  const v = (k) => (h.online ? value(k) : null)
  const memGb = v('mem') == null ? null : (h.ramGb * v('mem')) / 100
  return [
    { key: 'cpu', label: 'CPU', value: num(v('cpu'), 1), unit: '%', ratio: v('cpu') / 100, sub: `${h.cores} vCPU`, level: lvl('cpu') },
    { key: 'mem', label: t('hosts.chart.memory'), value: num(v('mem'), 1), unit: '%', ratio: v('mem') / 100, sub: t('hosts.host.memSub', { used: num(memGb, 1), total: h.ramGb }), level: lvl('mem') },
    { key: 'disk', label: t('hosts.host.diskLabel'), value: num(v('disk'), 1), unit: '%', ratio: v('disk') / 100, sub: t('hosts.host.diskSub'), level: lvl('disk') },
    { key: 'load', label: t('hosts.host.loadLabel'), value: num(v('load'), 2), unit: '', ratio: v('load') / h.cores, sub: t('hosts.host.loadSub', h.cores), level: lvl('load') },
    { key: 'net', label: t('hosts.chart.network'), value: num(v('net')), unit: t('hosts.unit.mbit'), ratio: null, sub: t('hosts.host.netSub'), level: 'ok' },
    { key: 'temp', label: t('hosts.host.temp'), value: num(v('temp')), unit: '°C', ratio: v('temp') / 100, sub: 'CPU package', level: lvl('temp') },
  ]
})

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
    const els = [...document.querySelectorAll('.host-sec')]
    if (!els.length) return
    const scroller = e?.target instanceof Element ? e.target : document.scrollingElement
    // Scrolling inside nested blocks (the navigation itself, for example) does not count
    if (!scroller.contains(els[0])) return
    const atEnd = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 8
    const passed = els.filter((el) => el.getBoundingClientRect().top <= 140)
    const el = atEnd ? els.at(-1) : passed.at(-1) ?? els[0]
    active.value = el.id.replace('sec-', '')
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

const crumbs = [{ label: t('hosts.list.title'), to: '/hosts' }]
</script>

<template>
  <PageTopBar :title="host?.id ?? t('hosts.host.fallbackTitle')" :crumbs="crumbs">
    <TelemetryControls class="hide-sm" />
  </PageTopBar>

  <div v-if="!host" class="host-page host-page--missing">
    <h1>{{ t('hosts.host.notFound') }}</h1>
    <p>{{ t('hosts.host.notFoundText', { id: route.params.id }) }}</p>
    <UiButton as="RouterLink" to="/hosts" variant="primary">{{ t('hosts.host.allHosts') }}</UiButton>
  </div>

  <div v-else :key="host.id" class="host-page">
    <header class="host-head">
      <div class="host-head__title">
        <UiStatusDot :status="hostStatus(host)" />
        <h1>{{ host.id }}</h1>
        <UiBadge :tone="status.tone">{{ status.label }}</UiBadge>
      </div>
      <ul class="host-head__facts">
        <li>
          <UiLetterBadge :letter="project.letter" :tint="project.tint" size="xs" />
          {{ project.name }}
        </li>
        <li><Server :size="14" />{{ host.os }} · {{ host.arch }}</li>
        <li><Cpu :size="14" />{{ host.cores }} vCPU</li>
        <li><MemoryStick :size="14" />{{ t('hosts.unit.gbN', { n: host.ramGb }) }}</li>
        <li><Network :size="14" /><span class="tnum">{{ host.ip }}</span></li>
        <li><Clock :size="14" />{{ t('hosts.host.uptime', { n: host.uptimeDays }) }}</li>
        <li class="host-head__agent">{{ t('hosts.host.agent', { v: host.agent }) }}</li>
      </ul>
      <div v-if="host.tags?.length" class="host-head__tags">
        <UiTag v-for="tag in host.tags" :key="tag" :tag="tag" />
      </div>
    </header>

    <div v-if="!host.online" class="host-banner">
      {{ t('hosts.host.silentBanner', { min: host.silentMin }) }}
    </div>
    <ul v-else-if="alerts.length" class="host-alerts">
      <li v-for="a in alerts" :key="a.id">
        <UiStatusDot :status="a.severity === 'critical' ? 'crit' : 'warn'" />
        <span><b>{{ a.name }}</b> · {{ a.value }} · {{ timeAgo(a.sinceMin) }}</span>
      </li>
    </ul>

    <section class="host-gauges" :aria-label="t('hosts.host.gaugesAria')">
      <GaugeTile v-for="g in gauges" :key="g.key" v-bind="g" />
    </section>

    <nav class="host-nav" :aria-label="t('hosts.host.sections')">
      <UiSegmented :model-value="active" :options="NAV" size="sm" :label="t('hosts.host.sections')" @update:model-value="goTo" />
    </nav>

    <section v-for="s in sections" :id="`sec-${s.id}`" :key="s.id" class="host-sec">
      <h2>{{ s.title }}</h2>
      <div class="host-sec__grid">
        <ChartPanel v-for="c in s.charts" :key="c.id" :chart="c" :labels="tel.axisLabels.value" :tip-labels="tel.labels.value" />
      </div>
    </section>

    <SelectionBar :query="{ host: host.id }" />

    <section id="sec-containers" class="host-sec">
      <h2>
        {{ t('hosts.host.containers') }}
        <span class="tnum">{{ t('hosts.host.containersRunning', { running: host.containers.running, total: host.containers.total }) }}</span>
      </h2>
      <ContainersTable :host="host" :containers="containers" :host-cpu="host.online ? value('cpu') : null" />
    </section>
  </div>
</template>

<style scoped>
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

.host-head__agent {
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
  color: #a63a29;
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

.host-gauges {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 18px;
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
  padding-top: 22px;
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

.host-sec__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

@container (max-width: 1180px) {
  .host-gauges {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@container (max-width: 760px) {
  .host-sec__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@container (max-width: 520px) {
  .host-gauges {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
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
