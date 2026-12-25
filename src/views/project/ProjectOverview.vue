<script setup>
import { computed, ref } from 'vue'
import { CheckCircle2, CircleSlash } from 'lucide-vue-next'
import PageSplit from '@/components/aside/PageSplit.vue'
import UiFitList from '@/components/ui/UiFitList.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import HostsEmpty from '@/components/hosts/HostsEmpty.vue'
import HostLoadList from '@/components/projects/HostLoadList.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import { useAlertHistory, useAlerting } from '@backend/alerting'
import { useFleet } from '@backend/fleet'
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

// Project overview: what needs attention, load, team and events. The numbers are in the project header.
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})
defineEmits(['addHost'])

const al = useAlerting()
const fleet = useFleetState()
const src = useSources()
const { ready, canAddTo } = useFleet()
const base = computed(() => `/projects/${props.project.id}`)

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
const SHORT = 7
const all = ref(false)
// No "show more" button for the sake of a single line
const shown = computed(() => (all.value || attention.value.length <= SHORT + 1 ? attention.value : attention.value.slice(0, SHORT)))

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
  props.project.members.map((m) => ({ ...m, initials: initials(m.name), color: avatarColor(m.email) })).slice(0, 4),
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
    .slice(0, 30)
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
    <!-- The expanded attention list can get long: then the right column moves along with the screen -->
    <PageSplit :fill="!all">
      <section v-if="projectHosts.length || attention.length" class="pcard">
        <header class="pcard__head">
          <h2>{{ t('projects.overview.attention') }}</h2>
          <span v-if="attention.length" class="tnum">{{ attention.length }}</span>
        </header>
        <TransitionGroup v-if="attention.length" tag="ul" name="att" class="att">
          <li v-for="it in shown" :key="it.key">
            <RouterLink :to="it.to" class="att__row">
              <UiStatusDot :status="it.tone" />
              <span class="att__text">
                <strong>{{ it.title }}</strong>
                <small v-if="it.text !== it.title">{{ it.text }}</small>
              </span>
              <span class="att__meta tnum">{{ it.meta }}</span>
            </RouterLink>
          </li>
        </TransitionGroup>
        <div v-else class="att__empty">
          <CheckCircle2 :size="22" />
          <p>{{ t('projects.overview.allCalm') }}</p>
        </div>
        <button v-if="attention.length > SHORT + 1" type="button" class="pcard__more" @click="all = !all">
          {{ all ? t('projects.overview.less') : t('projects.overview.more', { n: attention.length - SHORT }) }}
        </button>
      </section>

      <section v-if="projectHosts.length" class="pcard">
        <header class="pcard__head">
          <h2>{{ t('projects.overview.loadTitle') }}</h2>
          <UiSegmented v-model="metric" :options="metricOptions" size="sm" :label="t('projects.metric.label')" />
        </header>
        <HostLoadList :hosts="projectHosts" :metric="metric" />
        <UiLinkMore :to="`${base}/hosts`" class="pcard__foot">{{ t('projects.overview.allHosts') }}</UiLinkMore>
      </section>
      <HostsEmpty v-else-if="ready" :title="t('projects.overview.emptyTitle')" :can-add="canAddTo(project.id)" @add="$emit('addHost')" />

      <template #side>
        <section class="pcard">
          <header class="pcard__head">
            <h2>{{ t('projects.team.title') }}</h2>
            <RouterLink :to="`${base}/settings#members`" class="pcard__link">{{ t('projects.overview.manage') }}</RouterLink>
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

        <section v-if="projectHosts.length || events.length" class="pcard povw__events">
          <header class="pcard__head">
            <h2>{{ t('projects.overview.events') }}</h2>
            <RouterLink v-if="events.length" :to="`${base}/alerts`" class="pcard__link">{{ t('projects.alerts.history') }}</RouterLink>
          </header>
          <UiFitList v-if="events.length" :items="events" :row="48" :min="4" :max="30">
            <template #default="{ item: e }">
              <div class="event" :class="`is-${e.type}`">
                <time class="tnum">{{ sameDay(e.ts) ? clock(e.ts) : dayShort(e.ts) }}</time>
                <span class="event__dot" />
                <span class="event__text">
                  <span><strong>{{ e.what }}</strong> {{ e.text }}<template v-if="e.by"> · {{ e.by }}</template></span>
                  <small v-if="e.where">{{ e.where }}</small>
                </span>
              </div>
            </template>
          </UiFitList>
          <p v-else class="pcard__empty">{{ t('projects.overview.noEvents') }}</p>
        </section>
      </template>
    </PageSplit>
  </div>
</template>

<style scoped>
.povw {
  container-type: inline-size;
  padding-top: 6px;
}

/* ——— Cards ——— */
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

.pcard__more {
  align-self: flex-start;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.pcard__more:hover {
  color: var(--color-ink-black);
}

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
.povw__events {
  gap: 6px;
}

.event {
  display: grid;
  grid-template-columns: 46px 8px minmax(0, 1fr);
  gap: 10px;
  padding: 6px 0;
  font-size: 13px;
}

.event time {
  font-size: 12px;
  line-height: 18px;
  color: var(--color-ash-gray);
}

.event__dot {
  width: 8px;
  height: 8px;
  margin-top: 5px;
  border-radius: 50%;
  background: var(--color-smoke-gray);
}

.is-fired .event__dot {
  background: var(--status-crit);
}

.is-resolved .event__dot {
  background: var(--status-ok);
}

.is-acked .event__dot {
  background: var(--series-1);
}

.event__text > * {
  display: block;
  overflow: hidden;
  line-height: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.event strong {
  font-weight: 500;
}

.event small {
  font-size: 12px;
  color: var(--color-slate-gray);
}
</style>
