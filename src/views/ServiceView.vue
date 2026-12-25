<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Plug, ScrollText } from 'lucide-vue-next'
import { Controls } from '@backend/controls'
import { useServicePage } from '@backend/services'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import ChartPanel from '@/components/charts/ChartPanel.vue'
import SelectionBar from '@/components/charts/SelectionBar.vue'
import FleetContainersTable from '@/components/containers/FleetContainersTable.vue'
import GaugeTile from '@/components/hosts/GaugeTile.vue'
import LogViewer from '@/components/hosts/LogViewer.vue'
import ConnectModal from '@/components/services/ConnectModal.vue'
import ServiceLinks from '@/components/services/ServiceLinks.vue'
import { provideCrosshair } from '@/composables/useCrosshair'
import { provideTimeSelection } from '@/composables/useTimeSelection'
import { sortContainers } from '@/lib/containerRows'
import { bytesMb, num, timeAgo } from '@/lib/format'
import { TYPES, iconOf, typeLabel } from '@/lib/services'
import { t } from '@/i18n'

// Service page: how the program is doing as a whole, what it consists of and what is known about it.
// Without connected metrics it shows everything the agent provides; with them, also charts for the program type
const route = useRoute()
const router = useRouter()
provideCrosshair()
provideTimeSelection()

const { state, s, hosts, source, resources, rules, setRule, points } = useServicePage(() => route.params.id)
const crumbs = [{ label: t('services.list.title'), to: '/services' }]

const tabs = computed(() => [
  { value: 'summary', label: t('services.page.tabSummary') },
  { value: 'copies', label: t('services.page.tabCopies', { n: s.value.total }) },
  { value: 'logs', label: t('services.page.tabLogs') },
  { value: 'rules', label: t('services.page.tabRules', { n: rules.value.length }) },
])
const tab = computed({
  get: () => (['copies', 'logs', 'rules'].includes(route.query.tab) ? route.query.tab : 'summary'),
  set: (v) => router.replace({ query: { ...route.query, tab: v === 'summary' ? undefined : v } }),
})

const gauges = computed(() => {
  const x = s.value
  return [
    ...x.main.map(({ key, label, value, unit, sub, ratio = null, level = 'ok' }) => ({ key, label, value, unit, sub, ratio, level })),
    { key: 'cpu', label: 'CPU', value: num(x.cpu, 1), unit: '%', sub: x.total > 1 ? t('services.page.cpuSub') : '' },
    { key: 'ram', label: t('hosts.chart.memory'), value: bytesMb(x.mem), sub: x.total > 1 ? t('services.page.cpuSub') : '' },
    ...(x.restarts == null || x.main.length > 3 ? [] : [{ key: 'restarts', label: t('services.page.restarts'), value: String(x.restarts), sub: t('services.page.restartsSub'), level: x.restarts > 2 ? 'crit' : 'ok' }]),
  ]
})

const sort = ref({ key: 'attention', dir: 'desc' })
const copyGroups = computed(() => [{ key: 'all', label: null, rows: sortContainers(s.value.copies, sort.value) }])

// Logs are of one replica: open the one in trouble first
const picked = ref('')
const copy = computed(() => s.value.copies.find((c) => c.id === picked.value) ?? sortContainers(s.value.copies, { key: 'attention', dir: 'desc' })[0])
const copyOptions = computed(() => s.value.copies.map((c) => ({ value: c.id, label: `${c.host} · ${c.name}` })))
watch(() => route.params.id, () => (picked.value = ''))

const connecting = ref(false)
const allOn = computed(() => rules.value.every((r) => r.on))
const enableAll = () => rules.value.forEach((r) => setRule(r.key, true))
const logQuery = computed(() => ({ name: s.value.name, project: s.value.project.id }))
</script>

<template>
  <PageTopBar :title="s?.name ?? t('services.page.fallbackTitle')" :crumbs="crumbs">
    <Controls class="hide-sm" />
  </PageTopBar>

  <div v-if="state === 'missing'" class="svc svc--missing">
    <h1>{{ t('services.page.notFound') }}</h1>
    <p>{{ t('services.page.notFoundText') }}</p>
    <UiButton as="RouterLink" to="/services" variant="primary">{{ t('services.page.allServices') }}</UiButton>
  </div>

  <div v-else :key="s.id" class="svc">
    <header class="svc__head">
      <div class="svc__title">
        <UiStatusDot :status="s.dot" />
        <h1>{{ s.name }}</h1>
        <UiBadge :tone="s.tone">{{ s.label }}</UiBadge>
        <span v-if="s.total > 1" class="svc__copies tnum">{{ t('services.copiesOf', { n: s.running, total: s.total }) }}</span>
      </div>
      <ul class="svc__facts">
        <li><UiLetterBadge :letter="s.project.letter" :tint="s.project.tint" size="xs" />{{ s.project.name }}</li>
        <li><component :is="iconOf(s)" :size="14" />{{ [typeLabel(s), s.type && s.versions.join(', ')].filter(Boolean).join(' ') }}</li>
        <li v-if="s.stack">{{ s.stack }}</li>
        <li v-if="s.origin !== 'container'">{{ t(`services.origin.${s.origin}`) }}</li>
      </ul>
    </header>

    <ul v-if="s.alerts.length || s.hostAlerts.length" class="svc__alerts" :class="{ 'is-crit': [...s.alerts, ...s.hostAlerts].some((a) => a.severity === 'critical') }">
      <li v-for="a in s.alerts" :key="a.id"><UiStatusDot :status="a.severity === 'critical' ? 'crit' : 'warn'" /><span><b>{{ a.name }}</b> · {{ a.value }} · {{ timeAgo(a.sinceMin) }}</span></li>
      <li v-for="a in s.hostAlerts" :key="a.id">
        <UiStatusDot :status="a.severity === 'critical' ? 'crit' : 'warn'" />
        <RouterLink :to="`/hosts/${a.host}`">{{ t('services.page.onHost', { host: a.host, alert: a.name, value: a.value }) }}</RouterLink>
      </li>
    </ul>

    <section class="svc__gauges" :aria-label="t('hosts.host.gaugesAria')">
      <GaugeTile v-for="g in gauges" :key="g.key" v-bind="g" />
    </section>

    <ServiceLinks :service="s" :hosts="hosts" :source="source" @copies="tab = 'copies'" />

    <UiSegmented v-model="tab" :options="tabs" size="sm" :label="t('services.page.sections')" class="svc__tabs" />

    <template v-if="tab === 'summary'">
      <section v-if="s.metrics === 'off'" class="svc__offer">
        <div>
          <h2>{{ t('services.offer.title', { type: typeLabel(s) }) }}</h2>
          <p>{{ t('services.offer.text') }}</p>
        </div>
        <UiButton variant="primary" @click="connecting = true"><Plug />{{ t('services.offer.action') }}</UiButton>
      </section>

      <section v-if="s.charts.length" class="svc__sec">
        <h2>{{ TYPES[s.type] ? t('services.page.typed', { type: typeLabel(s) }) : t('services.page.requests') }}</h2>
        <div class="svc__grid">
          <ChartPanel v-for="c in s.charts" :key="c.id" :chart="c" :labels="points.axis.value" :tip-labels="points.tips.value" :height="150" />
        </div>
      </section>
      <section v-if="resources.length" class="svc__sec">
        <h2>{{ t('services.page.resources') }}</h2>
        <div class="svc__grid">
          <ChartPanel v-for="c in resources" :key="c.id" :chart="c" :labels="points.axis.value" :tip-labels="points.tips.value" :height="150" />
        </div>
      </section>
      <SelectionBar :points="points" :query="logQuery" />
    </template>

    <section v-else-if="tab === 'copies'">
      <FleetContainersTable v-if="s.copies.length" v-model:sort="sort" :groups="copyGroups" />
      <template v-else>
        <p class="svc__note">{{ s.origin === 'otlp' ? t('services.page.instances') : t('services.page.program', { host: s.hosts[0] }) }}</p>
        <ul v-if="s.instances" class="svc__rows">
          <li v-for="i in s.instances" :key="i.name"><b>{{ i.name }}</b><span class="tnum">{{ i.version }}</span></li>
        </ul>
      </template>
    </section>

    <section v-else-if="tab === 'logs'">
      <template v-if="copy">
        <label v-if="s.copies.length > 1" class="svc__pick"><span>{{ t('services.page.logsOf') }}</span><UiSelect :model-value="copy.id" :options="copyOptions" size="sm" @update:model-value="picked = $event" /></label>
        <LogViewer :key="copy.id" :container="copy" :live="points.live.value" />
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

    <ConnectModal v-model:open="connecting" :service="s" />
  </div>
</template>

<style scoped>
.svc {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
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

.svc__copies {
  font-size: 13px;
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

.svc__gauges {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(165px, 1fr));
  gap: 10px;
  margin-bottom: 12px;
}

.svc__tabs {
  margin-bottom: 20px;
}

.svc__sec {
  margin-bottom: 28px;
}

.svc h2 {
  font-size: 15px;
  font-weight: 500;
}

.svc__sec h2 {
  margin-bottom: 12px;
}

.svc__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 340px), 1fr));
  gap: 12px;
}

.svc__offer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px 28px;
  margin-bottom: 26px;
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

  .svc__gauges {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
