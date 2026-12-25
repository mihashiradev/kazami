<script setup>
import { computed } from 'vue'
import { CircleCheck, Eye, OctagonAlert, TriangleAlert } from 'lucide-vue-next'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import ResourceList from './simple/ResourceList.vue'
import HostsTable from './simple/HostsTable.vue'
import { useAlerting } from '@backend/alerting'
import { useSources } from '@backend/sources'
import { useLogErrors } from '@backend/overview'
import { useFleetState } from '@/composables/useFleetState'
import { num, timeAgo } from '@/lib/format'
import { t } from '@/i18n'

// Simple Overview: the state of the system on one screen. First the answer to "is everything all right",
// then load, hosts, containers, logs and data flow, each in one or two lines.
// No averaging over hosts: a specific machine is visible everywhere.
const fleet = useFleetState()
const { rows, online, firing, pending, containers } = fleet
const al = useAlerting()
const src = useSources()

const alertingHosts = computed(() => new Set(firing.value.map((a) => a.host)))

// ——— What needs attention ———
const issues = computed(() => {
  const out = firing.value.map((a) => ({
    id: `a${a.id}`,
    level: a.severity === 'critical' ? 'crit' : 'warn',
    title: a.name,
    detail: [a.where, a.where !== a.host && a.host, fleet.projectById(a.project)?.name, a.value].filter(Boolean).join(' · '),
    since: a.sinceMin,
    to: a.to,
  }))
  // A silent host matters more than its containers; if an alert already fires for a host, we do not repeat it on a second line
  for (const r of rows.value) {
    if (r.host.online || alertingHosts.value.has(r.id)) continue
    out.push({ id: `h${r.id}`, level: 'crit', title: t('projects.overview.hostOffline', { host: r.id }), detail: [r.project.id && r.project.name, t('fleet.silentReason')].filter(Boolean).join(' · '), since: r.host.silentMin, to: `/hosts/${r.id}` })
  }
  for (const c of fleet.containerIssues.value) {
    if (c.kind === 'silent' || alertingHosts.value.has(c.host)) continue
    out.push({
      id: `c${c.id}`,
      level: c.kind === 'unhealthy' ? 'warn' : 'crit',
      title: t(`overview.simple.issues.${c.kind === 'exited' ? 'ctrExited' : c.kind === 'restarting' ? 'ctrRestarting' : 'ctrUnhealthy'}`, { name: c.name }),
      detail: [c.host, c.reason].filter(Boolean).join(' · '),
      since: c.sinceMin,
      to: c.to,
    })
  }
  for (const c of al.state.channels.filter((c) => c.enabled && al.channelStatus.value[c.id]?.last?.status === 'error')) {
    out.push({ id: `n${c.id}`, level: 'warn', title: t('overview.simple.issues.channelFailing', { name: c.name }), detail: al.channelStatus.value[c.id].last.error, to: { path: '/notifications', query: { channel: c.id } } })
  }
  const unknown = src.counts.value.unknown
  if (unknown) out.push({ id: 'src', level: 'warn', title: t('overview.simple.issues.unknownSources', unknown), detail: t('overview.simple.issues.unknownSourcesDetail'), to: '/settings/sources' })
  const rank = { crit: 0, warn: 1 }
  return out.sort((a, b) => rank[a.level] - rank[b.level] || (a.since ?? 1e9) - (b.since ?? 1e9))
})
const ISSUES_SHOWN = 6
const crit = computed(() => issues.value.filter((i) => i.level === 'crit').length)

// ——— Status in one line ———
const status = computed(() => {
  const n = issues.value.length
  if (crit.value) return { tone: 'crit', icon: OctagonAlert, title: t('overview.simple.status.critTitle'), text: t('overview.simple.status.critText', { urgent: t('overview.simple.status.urgent', crit.value), items: t('overview.simple.status.items', n) }) }
  if (n) return { tone: 'warn', icon: TriangleAlert, title: t('overview.simple.status.warnTitle'), text: t('overview.simple.status.warnText', n) }
  return { tone: 'ok', icon: CircleCheck, title: t('overview.simple.status.okTitle'), text: t('overview.simple.status.okText') }
})

// ——— Logs: errors over the last hour and what to compare with ———
const { visible: seesLogs, data: logs, failed: logsFailed } = useLogErrors()
const topMax = computed(() => logs.value.top[0]?.n ?? 1)

// ——— Containers ———
const CTR_TONE = { ok: 'ok', unhealthy: 'warn', restarting: 'crit', exited: 'crit', silent: 'off', stopped: 'off' }
const { containerStates: ctrStates } = fleet
const ctrIssues = computed(() => fleet.containerIssues.value.slice(0, 4))

// ——— Projects ———
const projects = computed(() =>
  fleet.projects.value.map((p) => {
    const hosts = fleet.hostsOf(p.id)
    const up = hosts.filter((r) => r.host.online).length
    const burning = firing.value.filter((a) => a.project === p.id)
    const ctrBad = fleet.containerIssues.value.filter((c) => c.kind !== 'silent' && c.project === p.id).length
    const critical = burning.some((a) => a.severity === 'critical') || up < hosts.length
    return { ...p, hosts: hosts.length, online: up, firing: burning.length, ctrBad, status: critical ? 'crit' : burning.length || ctrBad ? 'warn' : 'ok' }
  }),
)

</script>

<template>
  <div class="simple">
    <!-- Status in one line -->
    <section class="status" :class="`is-${status.tone}`" aria-live="polite">
      <component :is="status.icon" :size="22" class="status__icon" />
      <div class="status__text">
        <b>{{ status.title }}</b>
        <span>{{ status.text }}</span>
      </div>
      <ul class="status__kpis">
        <li>
          <RouterLink to="/hosts"><b class="tnum">{{ online.length }}<small>/{{ rows.length }}</small></b>{{ t('overview.simple.kpi.hostsOnline') }}</RouterLink>
        </li>
        <li>
          <RouterLink to="/containers"><b class="tnum">{{ containers.running }}<small>/{{ containers.total }}</small></b>{{ t('overview.simple.kpi.containers') }}</RouterLink>
        </li>
        <li>
          <RouterLink to="/alerts"><b class="tnum">{{ firing.length }}</b>{{ t('overview.simple.kpi.alerts', firing.length) }}</RouterLink>
        </li>
        <li v-if="seesLogs && logs.errors != null">
          <RouterLink :to="{ path: '/logs', query: { level: 'error' } }"><b class="tnum">{{ num(logs.errors) }}</b>{{ t('overview.simple.kpi.logErrors', logs.errors) }}</RouterLink>
        </li>
      </ul>
    </section>

    <!-- What is on fire and where we will hit limits -->
    <div class="row row--2">
      <UiCard class="card" :aria-label="t('overview.simple.issues.title')">
        <UiCardHeader :title="t('overview.simple.issues.title')">
          <span class="tnum card__hint">{{ issues.length }}</span>
        </UiCardHeader>
        <ul v-if="issues.length" class="issues">
          <li v-for="i in issues.slice(0, ISSUES_SHOWN)" :key="i.id">
            <RouterLink :to="i.to" class="issue" :class="`is-${i.level}`">
              <span class="issue__text">
                <b>{{ i.title }}</b>
                <small>{{ i.detail }}</small>
              </span>
              <span v-if="i.since != null" class="issue__since tnum">{{ timeAgo(i.since) }}</span>
            </RouterLink>
          </li>
        </ul>
        <UiEmpty v-else bare compact tone="ok" :icon="CircleCheck" :text="t('overview.simple.issues.calm')" />
        <p v-if="pending.length" class="watching">
          <Eye :size="14" class="watching__icon" />{{ t('overview.simple.issues.pending') }} <template v-for="(a, k) in pending.slice(0, 3)" :key="a.id">{{ k ? ', ' : '' }}{{ a.where ? t('overview.simple.issues.pendingItem', { alert: a.name, host: a.where }) : a.name }}</template><template v-if="pending.length > 3"> {{ t('overview.simple.res.andMore', { n: pending.length - 3 }) }}</template>
        </p>
        <UiLinkMore to="/alerts" class="card__more">
          {{ issues.length > ISSUES_SHOWN ? t('overview.simple.issues.more', { n: issues.length - ISSUES_SHOWN }) : t('overview.simple.issues.allAlerts') }}
        </UiLinkMore>
      </UiCard>

      <UiCard class="card" :aria-label="t('overview.simple.resources.title')">
        <UiCardHeader :title="t('overview.simple.resources.title')">
          <span class="card__hint">{{ t('overview.simple.resources.hint') }}</span>
        </UiCardHeader>
        <ResourceList />
      </UiCard>
    </div>

    <!-- All hosts -->
    <UiCard class="card" :aria-label="t('overview.simple.hosts.title')">
      <UiCardHeader :title="t('overview.simple.hosts.title')">
        <span class="card__hint">{{ t('overview.simple.hosts.hint') }}</span>
      </UiCardHeader>
      <HostsTable :limit="8" />
    </UiCard>

    <!-- Containers, logs, projects -->
    <div class="row row--3">
      <UiCard class="card" :aria-label="t('overview.simple.containers.title')">
        <UiCardHeader :title="t('overview.simple.containers.title')">
          <span class="tnum card__hint">{{ t('overview.simple.containers.running', { running: containers.running, total: containers.total }) }}</span>
        </UiCardHeader>
        <div class="stack" role="img" :aria-label="ctrStates.map((s) => `${s.label}: ${s.n}`).join(', ')">
          <span v-for="s in ctrStates" :key="s.key" :class="`is-${CTR_TONE[s.key]}`" :style="{ flexGrow: s.n }" :title="`${s.label}: ${s.n}`" />
        </div>
        <ul class="states">
          <li v-for="s in ctrStates" :key="s.key">
            <UiStatusDot :status="CTR_TONE[s.key]" />{{ s.label }}<b class="tnum">{{ s.n }}</b>
          </li>
        </ul>
        <ul v-if="ctrIssues.length" class="cissues">
          <li v-for="c in ctrIssues" :key="c.id">
            <RouterLink :to="c.to">
              <b>{{ c.kind === 'silent' ? t('overview.simple.containers.silentCount', { n: c.count, host: c.host }) : c.name }}</b>
              <small>{{ c.kind === 'silent' ? t('overview.simple.containers.agentDown') : `${c.host} · ${c.badge}` }}</small>
            </RouterLink>
          </li>
        </ul>
        <UiLinkMore to="/containers" class="card__more">{{ t('overview.simple.containers.all') }}</UiLinkMore>
      </UiCard>
      <UiCard class="card" :aria-label="t('overview.simple.logs.title')">
        <UiCardHeader :title="t('overview.simple.logs.title')">
          <span class="card__hint">{{ t('overview.simple.logs.hint') }}</span>
        </UiCardHeader>
        <p v-if="!seesLogs || logsFailed" class="lnone">{{ logsFailed || t('overview.simple.logs.noAccess') }}</p>
        <p v-else-if="logs.errors === 0" class="calm"><CircleCheck :size="16" />{{ t('overview.simple.logs.none') }}</p>
        <p v-else-if="logs.errors != null" class="big tnum">
          {{ num(logs.errors) }}
          <small v-if="logs.delta != null" :class="logs.delta > 20 ? 'is-up' : logs.delta < -20 ? 'is-down' : ''">
            {{ t('overview.simple.logs.vsPrev', { arrow: logs.delta > 0 ? '↑' : '↓', pct: Math.abs(Math.round(logs.delta)) }) }}
          </small>
        </p>
        <ul class="lsrc">
          <li v-for="x in logs.top" :key="x.key">
            <RouterLink :to="{ path: '/logs', query: { level: 'error', ...x.query } }">
              <span class="lsrc__name">{{ x.label }}</span>
              <b class="tnum">{{ num(x.n) }}</b>
              <i :style="{ width: `${(x.n / topMax) * 100}%` }" />
            </RouterLink>
          </li>
        </ul>
        <UiLinkMore :to="{ path: '/logs', query: { level: 'error' } }" class="card__more">{{ t('overview.simple.logs.open') }}</UiLinkMore>
      </UiCard>

      <UiCard class="card" :aria-label="t('overview.simple.projects.title')">
        <UiCardHeader :title="t('overview.simple.projects.title')" />
        <ul class="projects">
          <li v-for="p in projects" :key="p.id">
            <RouterLink :to="`/projects/${p.id}`" class="project">
              <UiLetterBadge :letter="p.letter" :tint="p.tint" size="sm" />
              <span class="project__name">{{ p.name }}</span>
              <span class="project__meta tnum">
                <span :class="{ 'is-crit': p.online < p.hosts }">{{ t('overview.simple.projects.hosts', { online: p.online, total: p.hosts }) }}</span>
                <span v-if="p.firing" class="is-crit">{{ t('overview.simple.projects.alerts', p.firing) }}</span>
                <span v-if="p.ctrBad" class="is-warn">{{ t('overview.simple.projects.ctrIssues', p.ctrBad) }}</span>
              </span>
              <UiStatusDot :status="p.status" />
            </RouterLink>
          </li>
        </ul>
        <UiLinkMore to="/projects" class="card__more">{{ t('overview.simple.projects.all') }}</UiLinkMore>
      </UiCard>
    </div>
  </div>
</template>

<style scoped>
.simple {
  display: flex;
  flex-direction: column;
  gap: 12px;
  container-type: inline-size;
}

/* ——— Status ——— */
.status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 20px;
  padding: 14px 18px;
  border-radius: var(--radius-card);
  color: var(--t-ink);
  background: var(--t-bg);
}

.status.is-ok {
  --t-bg: var(--green-bg);
  --t-ink: var(--green-ink);
}

.status.is-warn {
  --t-bg: var(--orange-bg);
  --t-ink: var(--orange-ink);
}

.status.is-crit {
  --t-bg: var(--crit-bg);
  --t-ink: var(--crit-deep);
}

.status__icon {
  flex: none;
  stroke-width: 1.9;
}

.status__text {
  display: flex;
  flex-direction: column;
  min-width: 180px;
  line-height: 1.3;
}

.status__text b {
  font-size: 16px;
  font-weight: 500;
}

.status__text span {
  font-size: 13px;
  opacity: 0.8;
}

.status__kpis {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 6px;
}

.status__kpis a {
  display: flex;
  align-items: baseline;
  gap: 6px;
  height: 34px;
  padding: 0 12px;
  border-radius: 10px;
  font-size: 12.5px;
  line-height: 34px;
  white-space: nowrap;
  background: rgb(var(--lift) / 0.55);
  transition: background 0.15s;
}

.status__kpis a:hover {
  background: rgb(var(--lift) / 0.9);
}

.status__kpis b {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 15px;
  font-weight: 500;
}

.status__kpis small {
  font-size: 12px;
  opacity: 0.6;
}

/* ——— Grid ——— */
.row {
  display: grid;
  gap: 12px;
}

.row--2 {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.row--3 {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.card {
  gap: 12px;
}

.card__hint {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.card__more {
  margin-top: auto;
}

/* ——— Attention ——— */
.issues {
  display: flex;
  flex-direction: column;
}

.issues li + li {
  border-top: 1px solid var(--line);
}

.issue {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 0 8px 12px;
  border-left: 2.5px solid var(--status-warn);
}

.issue.is-crit {
  border-left-color: var(--status-crit);
}

.issue:hover .issue__text b {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.issue__text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.issue__text b {
  overflow: hidden;
  font-size: 13.5px;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.issue__text small,
.issue__since {
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-ash-gray);
}

.issue__since {
  flex: none;
}

.calm {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  color: var(--green-accent);
}

.watching__icon {
  margin-right: 6px;
  vertical-align: -2px;
}

.watching {
  line-height: 1.5;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

/* ——— Containers ——— */
.stack {
  display: flex;
  gap: 2px;
  height: 10px;
  overflow: hidden;
  border-radius: 5px;
}

.stack span {
  min-width: 4px;
  flex-basis: 0;
}

.stack .is-ok { background: var(--status-ok); }
.stack .is-warn { background: var(--status-warn); }
.stack .is-crit { background: var(--status-crit); }
.stack .is-off { background: var(--color-smoke-gray); }

.states {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px 16px;
  font-size: 13px;
}

.states li {
  display: flex;
  align-items: center;
  gap: 7px;
}

.states b {
  margin-left: auto;
  font-weight: 500;
}

.cissues {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.cissues a {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
  padding: 3px 0;
  font-size: 13px;
}

.cissues b {
  flex: none;
  font-weight: 500;
}

.cissues small {
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-ash-gray);
}

.cissues a:hover b {
  text-decoration: underline;
  text-underline-offset: 3px;
}

/* ——— Logs ——— */
.big {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 10px;
  font-size: 30px;
  font-weight: 500;
  letter-spacing: -0.6px;
  line-height: 1.1;
}

.big small {
  font-size: 12.5px;
  font-weight: 400;
  letter-spacing: 0;
  color: var(--color-slate-gray);
}

.big small.is-up {
  color: var(--crit-text);
}

.big small.is-down {
  color: var(--green-accent);
}

.lsrc {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.lsrc a {
  position: relative;
  display: flex;
  justify-content: space-between;
  gap: 10px;
  padding-bottom: 5px;
  font-size: 12.5px;
}

.lsrc__name {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.lsrc a:hover .lsrc__name {
  color: var(--color-ink-black);
}

.lsrc b {
  font-weight: 500;
}

.lsrc i {
  position: absolute;
  left: 0;
  bottom: 0;
  height: 3px;
  border-radius: 2px;
  background: var(--status-crit);
  opacity: 0.7;
}

/* ——— Projects ——— */
.projects {
  display: flex;
  flex-direction: column;
}

.projects li + li {
  border-top: 1px solid var(--line);
}

.project {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 46px;
}

.project__name {
  font-size: 13.5px;
  font-weight: 500;
}

.project:hover .project__name {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.project__meta {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 0 10px;
  min-width: 0;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.project__meta .is-crit {
  color: var(--crit-text);
}

.project__meta .is-warn {
  color: var(--warn-mid);
}

/* ——— Responsiveness by content width ——— */
@container (max-width: 1180px) {
  .row--3 {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .row--3 > :last-child {
    grid-column: 1 / -1;
  }
}

@container (max-width: 820px) {
  .row--2 {
    grid-template-columns: minmax(0, 1fr);
  }
  .status__kpis {
    justify-content: flex-start;
  }
}

@container (max-width: 640px) {
  .row--3 {
    grid-template-columns: minmax(0, 1fr);
  }
  .status {
    padding: 14px;
  }
  .status__kpis {
    flex-basis: 100%;
  }
  .status__kpis li {
    flex: 1 1 calc(50% - 6px);
  }
}

.lnone {
  font-size: 13px;
  color: var(--color-smoke-gray);
}
</style>
