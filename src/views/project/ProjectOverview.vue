<script setup>
import { computed } from 'vue'
import { AlertTriangle, Boxes, CheckCircle2, ChevronRight, CircleSlash, Server, Waypoints } from 'lucide-vue-next'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import HostLoadList from '@/components/projects/HostLoadList.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import { useAlertHistory, useAlerting } from '@backend/alerting'
import { useSources } from '@backend/sources'
import { usePreference } from '@/composables/usePreference'
import { useFleetState } from '@/composables/useFleetState'
import { roleLabel } from '@/lib/projectOptions'
import { matchLabels, renderTemplate } from '@/lib/alerting'
import { lastSeen } from '@/lib/sources'
import { avatarColor, initials } from '@/lib/people'
import { duration } from '@/lib/format'
import { t } from '@/i18n'
import { clock, dayShort } from '@/lib/time'

// Project overview: summary by layers, what needs attention, load and team.
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})

const al = useAlerting()
const fleet = useFleetState()
const src = useSources()
const base = computed(() => `/projects/${props.project.id}`)

// ——— Summary by layers ———
const tiles = computed(() => {
  const s = props.summary
  if (!s) return []
  return [
    {
      key: 'hosts',
      icon: Server,
      label: t('projects.stat.hosts'),
      value: `${s.online}`,
      of: s.hosts,
      note: !s.hosts
        ? t('projects.overview.hostsNone')
        : s.offline
          ? t('projects.overview.hostsOffline', { n: s.offline })
          : s.problemHosts
            ? t('projects.overview.hostsProblems', { n: s.problemHosts })
            : t('projects.overview.hostsAllOnline'),
      tone: s.offline ? 'crit' : s.problemHosts ? 'warn' : 'ok',
    },
    {
      key: 'containers',
      icon: Boxes,
      label: t('projects.stat.containers'),
      value: `${s.running}`,
      of: s.containers,
      note: !s.containers
        ? t('projects.overview.containersNone')
        : s.problemContainers
          ? t('projects.list.failedContainers', { n: s.problemContainers })
          : t('projects.overview.containersOk'),
      tone: s.problemContainers ? 'warn' : 'ok',
    },
    {
      key: 'alerts',
      icon: AlertTriangle,
      label: t('projects.stat.alerts'),
      value: `${s.firing}`,
      note: s.critical
        ? t('projects.overview.critical', s.critical)
        : [
            s.pending && t('projects.overview.pendingCount', { n: s.pending }),
            s.acked && t('projects.overview.ackedCount', { n: s.acked }),
            s.silenced && t('projects.overview.silencedCount', { n: s.silenced }),
          ]
            .filter(Boolean)
            .join(' · ') || (s.firing ? t('projects.overview.firing') : t('projects.overview.calm')),
      tone: s.critical ? 'crit' : s.firing ? 'warn' : 'ok',
    },
    {
      key: 'sources',
      icon: Waypoints,
      label: t('projects.stat.sources'),
      value: `${s.sources - s.staleSources}`,
      of: s.sources,
      note: s.staleSources
        ? t('projects.overview.sourcesStale', { n: s.staleSources })
        : s.sources
          ? t('projects.overview.sourcesOk')
          : t('projects.overview.sourcesNone'),
      tone: s.staleSources ? 'warn' : 'ok',
    },
  ]
})

// ——— Needs attention: everything urgent in one list ———
const minutesAgo = (ms) => Math.max(1, Math.round((Date.now() - ms) / 60000))
const own = computed(() => al.active.value.filter((a) => al.projectOf(a.labels) === props.project.id))
const attention = computed(() => {
  const id = props.project.id
  const items = []
  for (const a of own.value) {
    if (a.status === 'silenced') continue
    items.push({
      key: `a:${a.key}`,
      tone: a.rule.severity === 'critical' && a.status === 'firing' ? 'crit' : 'warn',
      title: a.rule.name,
      text: renderTemplate(a.rule.summary || a.rule.name, a.labels, a.valueText),
      meta:
        a.status === 'acked'
          ? t('projects.overview.ackedBy', { by: a.ack.by })
          : a.status === 'pending'
            ? t('projects.overview.pending')
            : duration(minutesAgo(a.firedAt)),
      to: `${base.value}/alerts`,
      rank: a.status === 'firing' ? (a.rule.severity === 'critical' ? 0 : 1) : 3,
    })
  }
  // What an alert is already firing about is not repeated as a second line
  const alerted = new Set(own.value.filter((a) => a.status === 'firing').map((a) => `${a.labels.host}/${a.labels.container ?? ''}`))
  for (const { host: h } of fleet.hostsOf(id)) {
    if (h.online || alerted.has(`${h.id}/`)) continue
    items.push({
      key: `h:${h.id}`,
      tone: 'crit',
      title: t('projects.overview.hostOffline', { host: h.id }),
      text: t('projects.overview.agentSilent'),
      meta: t('format.min', { n: h.silentMin }),
      to: `/hosts/${h.id}`,
      rank: 0,
    })
  }
  for (const c of fleet.containerIssues.value) {
    if (c.kind === 'silent' || c.project !== id || alerted.has(`${c.host}/${c.name}`)) continue
    items.push({
      key: `c:${c.id}`,
      tone: c.kind === 'unhealthy' ? 'warn' : 'crit',
      title: `${c.name} · ${c.badge}`,
      text: [c.host, c.reason].filter(Boolean).join(' — '),
      meta: c.sinceMin ? duration(c.sinceMin) : '',
      to: c.to,
      rank: 2,
    })
  }
  for (const s of src.sources.value.filter((x) => x.project === id && (x.status === 'stale' || x.status === 'error'))) {
    items.push({
      key: `s:${s.id}`,
      tone: 'warn',
      title: t('projects.overview.sourceTitle', { name: s.name }),
      text: s.status === 'error' ? t('projects.overview.sourceError') : t('projects.overview.sourceStale'),
      meta: lastSeen(s),
      to: `/settings/sources/${s.id}`,
      rank: 2,
    })
  }
  return items.sort((a, b) => a.rank - b.rank)
})

// ——— Host load ———
const metric = usePreference('project.mapMetric', 'cpu', ['cpu', 'mem', 'disk', 'load'])
const metricOptions = [
  { value: 'cpu', label: 'CPU' },
  { value: 'mem', label: 'RAM' },
  { value: 'disk', label: t('projects.metric.disk') },
  { value: 'load', label: 'Load' },
]
const projectHosts = computed(() => fleet.hostsOf(props.project.id))

// ——— Team and notifications ———
const members = computed(() =>
  props.project.members.map((m) => ({ ...m, initials: initials(m.name), color: avatarColor(m.email) })).slice(0, 5),
)
// Routes that catch this project's alerts: test them on typical labels
const seesRoutes = al.seesNotify
const routes = computed(() => {
  const probe = { project: props.project.id, severity: 'critical', alertname: '' }
  const own = al.state.routes.filter((r) => r.enabled !== false && r.matchers.some((m) => m.label === 'project') && matchLabels(r.matchers, { ...probe, severity: r.matchers.find((m) => m.label === 'severity')?.value ?? 'warning' }))
  const general = al.state.routes.filter((r) => r.enabled !== false && !r.matchers.some((m) => m.label === 'project'))
  return [...own, ...general].map((r) => ({ ...r, channelObjs: r.channels.map((c) => al.state.channels.find((x) => x.id === c)).filter(Boolean) }))
})

// ——— Recent events ———
const EVENT_TEXT = Object.fromEntries(['fired', 'resolved', 'acked', 'silenced'].map((k) => [k, t(`projects.event.${k}`)]))
const past = useAlertHistory(() => ({ project: props.project.id }))
const events = computed(() =>
  past.items.value
    .filter((e) => EVENT_TEXT[e.type])
    .slice(0, 7)
    .map((e) => ({
      id: e.id,
      ts: e.ts,
      type: e.type,
      what: e.title || e.labels?.alertname || t('projects.event.alert'),
      where: e.labels?.container ? `${e.labels.container} · ${e.labels.host}` : e.labels?.host ?? e.labels?.service ?? '',
      text: EVENT_TEXT[e.type],
      by: e.by,
    })),
)
const sameDay = (ms) => new Date(ms).toDateString() === new Date().toDateString()
</script>

<template>
  <div class="povw">
    <section class="povw__tiles" :aria-label="t('projects.overview.summary')">
      <RouterLink v-for="tl in tiles" :key="tl.key" :to="`${base}/${tl.key}`" class="ptile" :class="`is-${tl.tone}`">
        <span class="ptile__label"><component :is="tl.icon" :size="15" />{{ tl.label }}</span>
        <span class="ptile__value tnum">
          {{ tl.value }}<small v-if="tl.of != null"> / {{ tl.of }}</small>
        </span>
        <span class="ptile__note">{{ tl.note }}</span>
        <ChevronRight class="ptile__go" :size="16" />
      </RouterLink>
    </section>

    <div class="povw__grid">
      <section class="pcard povw__attention">
        <header class="pcard__head">
          <h2>{{ t('projects.overview.attention') }}</h2>
          <span v-if="attention.length" class="tnum">{{ attention.length }}</span>
        </header>
        <TransitionGroup v-if="attention.length" tag="ul" name="att" class="att">
          <li v-for="it in attention.slice(0, 7)" :key="it.key">
            <RouterLink :to="it.to" class="att__row">
              <UiStatusDot :status="it.tone" />
              <span class="att__text">
                <strong>{{ it.title }}</strong>
                <small>{{ it.text }}</small>
              </span>
              <span class="att__meta tnum">{{ it.meta }}</span>
            </RouterLink>
          </li>
        </TransitionGroup>
        <div v-else class="att__empty">
          <CheckCircle2 :size="22" />
          <p>{{ t('projects.overview.allCalm') }}</p>
        </div>
        <p v-if="attention.length > 7" class="pcard__more">{{ t('projects.overview.moreInTabs', { n: attention.length - 7 }) }}</p>
      </section>

      <section class="pcard povw__team">
        <header class="pcard__head">
          <h2>{{ t('projects.team.title') }}</h2>
          <RouterLink :to="`${base}/settings`" class="pcard__link">{{ t('projects.overview.manage') }}</RouterLink>
        </header>
        <ul class="team">
          <li v-for="m in members" :key="m.email">
            <span class="team__av" :style="{ background: m.color }">{{ m.initials }}</span>
            <span class="team__name">
              {{ m.name }}
              <small>{{ m.invited ? t('projects.team.invited') : roleLabel(m.role) }}</small>
            </span>
          </li>
        </ul>

        <h3 v-if="seesRoutes" class="team__sub">{{ t('projects.overview.routesTitle') }}</h3>
        <ul v-if="seesRoutes" class="routes">
          <li v-for="r in routes.slice(0, 3)" :key="r.id">
            <span class="routes__name">{{ r.name }}</span>
            <span class="routes__ch">
              <ChannelBadge v-for="c in r.channelObjs" :key="c.id" :channel="c" compact />
            </span>
          </li>
          <li v-if="!routes.length" class="routes__none">
            <CircleSlash :size="14" />
            {{ t('projects.overview.noRoutes') }}
          </li>
        </ul>
      </section>
    </div>

    <div class="povw__grid povw__grid--wide">
      <section class="pcard">
        <header class="pcard__head">
          <h2>{{ t('projects.overview.loadTitle') }}</h2>
          <UiSegmented v-model="metric" :options="metricOptions" size="sm" :label="t('projects.metric.label')" />
        </header>
        <HostLoadList v-if="projectHosts.length" :hosts="projectHosts" :metric="metric" />
        <p v-else class="pcard__empty">{{ t('projects.overview.loadEmpty') }}</p>
        <UiLinkMore :to="`${base}/hosts`" class="pcard__foot">{{ t('projects.overview.allHosts') }}</UiLinkMore>
      </section>

      <section class="pcard">
        <header class="pcard__head">
          <h2>{{ t('projects.overview.events') }}</h2>
          <RouterLink :to="`${base}/alerts`" class="pcard__link">{{ t('projects.alerts.history') }}</RouterLink>
        </header>
        <ol v-if="events.length" class="events">
          <li v-for="e in events" :key="e.id" :class="`is-${e.type}`">
            <time class="tnum">{{ sameDay(e.ts) ? clock(e.ts) : dayShort(e.ts) }}</time>
            <span class="events__dot" />
            <span class="events__text">
              <strong>{{ e.what }}</strong> {{ e.text }}<template v-if="e.by"> · {{ e.by }}</template>
              <small v-if="e.where">{{ e.where }}</small>
            </span>
          </li>
        </ol>
        <p v-else class="pcard__empty">{{ t('projects.overview.noEvents') }}</p>
      </section>
    </div>
  </div>
</template>

<style scoped>
.povw {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-top: 6px;
}

/* ——— Tiles ——— */
.povw__tiles {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}

.ptile {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 16px 18px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  transition: background 0.2s, box-shadow 0.25s, transform 0.25s var(--ease-out);
}

.ptile:hover {
  background: var(--color-paper-white);
  box-shadow: var(--shadow-float);
  transform: translateY(-1px);
}

.ptile__label {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.ptile__value {
  font-size: 28px;
  font-weight: 500;
  letter-spacing: -0.6px;
  line-height: 1.2;
}

.ptile__value small {
  font-size: 15px;
  font-weight: 400;
  letter-spacing: 0;
  color: var(--color-ash-gray);
}

.ptile__note {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.ptile.is-warn .ptile__note {
  color: var(--warn-text);
}

.ptile.is-crit .ptile__note {
  color: var(--crit-text);
}

.ptile.is-crit .ptile__value {
  color: var(--status-crit);
}

.ptile__go {
  position: absolute;
  top: 16px;
  right: 14px;
  color: var(--color-smoke-gray);
  transition: transform 0.2s var(--ease-out), color 0.2s;
}

.ptile:hover .ptile__go {
  color: var(--color-ink-black);
  transform: translateX(2px);
}

/* ——— Cards ——— */
.povw__grid {
  display: grid;
  grid-template-columns: minmax(0, 1.6fr) minmax(280px, 1fr);
  gap: 12px;
  align-items: start;
}

.povw__grid--wide {
  grid-template-columns: minmax(0, 1.6fr) minmax(280px, 1fr);
}

.pcard {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  padding: 18px 20px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.pcard__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
}

.pcard__head h2 {
  font-size: 15px;
  font-weight: 500;
}

.pcard__head > span {
  font-size: 13px;
  color: var(--color-ash-gray);
}

.pcard__head > :last-child:not(h2) {
  margin-left: auto;
}

.pcard__link {
  font-size: 13px;
  color: var(--color-slate-gray);
  transition: color 0.15s;
}

.pcard__link:hover {
  color: var(--color-ink-black);
}

.pcard__more,
.pcard__empty {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.pcard__foot {
  align-self: flex-start;
}

/* ——— Attention ——— */
.att {
  display: flex;
  flex-direction: column;
  margin: 0 -10px;
}

.att__row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 9px 10px;
  border-radius: 12px;
  transition: background 0.15s;
}

.att__row:hover {
  background: var(--color-paper-white);
}

.att__text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.att__text strong {
  font-size: 13.5px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.att__text small,
.att__meta {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.att__text small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.att__meta {
  white-space: nowrap;
}

.att__empty {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 0;
  font-size: 13.5px;
  color: var(--color-slate-gray);
}

.att__empty svg {
  flex: none;
  color: var(--status-ok);
}

.att-enter-active,
.att-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.att-enter-from,
.att-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

/* ——— Team ——— */
.team {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.team li {
  display: flex;
  align-items: center;
  gap: 10px;
}

.team__av {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  flex: none;
  border-radius: 50%;
  font-size: 11px;
  font-weight: 500;
  color: #fff;
}

.team__name {
  display: flex;
  flex-direction: column;
  min-width: 0;
  font-size: 13.5px;
}

.team__name small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.team__sub {
  margin-top: 6px;
  font-size: 13px;
  font-weight: 500;
}

.routes {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.routes li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: 13px;
}

.routes__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-ink-soft);
}

.routes__ch {
  display: flex;
  gap: 3px;
  flex: none;
}

.routes__none {
  justify-content: flex-start !important;
  color: var(--color-slate-gray);
}

/* ——— Events ——— */
.events {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}

.events li {
  position: relative;
  display: grid;
  grid-template-columns: 46px 10px minmax(0, 1fr);
  gap: 10px;
  padding: 6px 0;
  font-size: 13px;
}

.events time {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.events__dot {
  width: 8px;
  height: 8px;
  margin-top: 5px;
  border-radius: 50%;
  background: var(--color-smoke-gray);
}

.is-fired .events__dot {
  background: var(--status-crit);
}

.is-resolved .events__dot {
  background: var(--status-ok);
}

.is-acked .events__dot {
  background: var(--series-1);
}

.events__text {
  min-width: 0;
}

.events__text strong {
  font-weight: 500;
}

.events__text small {
  display: block;
  font-size: 12px;
  color: var(--color-slate-gray);
}

@container (max-width: 980px) {
  .povw__tiles {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .povw__grid,
  .povw__grid--wide {
    grid-template-columns: minmax(0, 1fr);
  }
}

@container (max-width: 420px) {
  .ptile__value {
    font-size: 24px;
  }

  .ptile {
    padding: 14px;
  }
}
</style>
