<script setup>
import { computed, ref } from 'vue'
import { BellOff, CircleCheck, History, Plus } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiAddTile from '@/components/ui/UiAddTile.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import ActiveAlertList from '@/components/alerts/ActiveAlertList.vue'
import AlertDetails from '@/components/alerts/AlertDetails.vue'
import AlertLabels from '@/components/alerts/AlertLabels.vue'
import RuleEditor from '@/components/alerts/RuleEditor.vue'
import SilenceEditor from '@/components/alerts/SilenceEditor.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import { useAlertHistory, useAlerting } from '@backend/alerting'
import { useAction } from '@/composables/useAction'
import { SEVERITIES, matchLabels, matcherText } from '@/lib/alerting'
import { t } from '@/i18n'
import { clock, dayShort, stamp } from '@/lib/time'

// Project alerts: what is firing now, where notifications go, silences and recent history.
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})

const al = useAlerting()
const { error, run } = useAction()
al.loadHints()
const id = computed(() => props.project.id)

// ——— Active ———
const own = computed(() => al.active.value.filter((a) => al.projectOf(a.labels) === id.value))
const RANK = { firing: 0, pending: 1, acked: 2, silenced: 3 }
const SEV = SEVERITIES.map((x) => x.value)
const filter = ref('all')
const filterOptions = computed(() => {
  const counts = ['firing', 'pending', 'acked', 'silenced'].map((s) => [s, own.value.filter((a) => a.status === s).length])
  return [
    { value: 'all', label: `${t('common.all')} · ${own.value.length}` },
    ...counts.filter(([, n]) => n).map(([s, n]) => ({ value: s, label: `${t(`projects.alerts.status.${s}`)} · ${n}` })),
  ]
})
const shown = computed(() =>
  own.value
    .filter((a) => filter.value === 'all' || a.status === filter.value)
    .sort((a, b) => RANK[a.status] - RANK[b.status] || SEV.indexOf(a.rule.severity) - SEV.indexOf(b.rule.severity)),
)

const detailsOpen = ref(false)
const detailsKey = ref(null)
const details = computed(() => al.active.value.find((a) => a.key === detailsKey.value) ?? null)
function openDetails(a) {
  detailsKey.value = a.key
  detailsOpen.value = true
}
const ruleOpen = ref(false)
const ruleEditing = ref(null)
function editRule(r) {
  ruleEditing.value = r
  detailsOpen.value = false
  ruleOpen.value = true
}

// ——— Silences ———
const silenceOpen = ref(false)
const silenceEditing = ref(null)
const silencePreset = ref(null)
function newSilence(preset) {
  silenceEditing.value = null
  silencePreset.value = preset
  silenceOpen.value = true
}
function silenceAlert(a) {
  const keys = ['alertname', 'host', 'container', 'service', 'mount'].filter((k) => a.labels[k])
  newSilence(keys.map((k) => ({ label: k, op: '=', value: a.labels[k] })))
}
// A silence belongs to the project if it silences the project itself or one of its hosts
const silences = computed(() => {
  const now = Date.now()
  return al.state.silences
    .filter((s) => s.endsAt > now)
    .filter((s) => s.matchers.some((m) => (m.label === 'project' && m.value === id.value) || (m.label === 'host' && al.hostProject(m.value) === id.value)))
    .map((s) => ({ ...s, src: s, planned: s.startsAt > now }))
})
const left = (ms) => {
  const min = Math.max(1, Math.round((ms - Date.now()) / 60000))
  return min < 60 ? t('format.min', { n: min }) : min < 1440 ? t('format.h', { n: Math.round(min / 60) }) : t('format.d', { n: Math.round(min / 1440) })
}

// ——— Routes: which routing rules catch the project's alerts ———
const channel = (cid) => al.state.channels.find((c) => c.id === cid)
const routes = computed(() => {
  const own = al.state.routes.filter((r) => r.matchers.some((m) => m.label === 'project' && matchLabels([m], { project: id.value })))
  const general = al.state.routes.filter((r) => !r.matchers.some((m) => m.label === 'project'))
  const list = [...own.map((r) => ({ ...r, scope: 'project' })), ...general.map((r) => ({ ...r, scope: 'all' }))]
  return list.map((r) => ({ ...r, channelObjs: r.channels.map(channel).filter(Boolean) }))
})
const fallback = computed(() => ({ ...al.state.defaultRoute, channelObjs: al.state.defaultRoute.channels.map(channel).filter(Boolean) }))

// ——— History ———
const EVENT_TEXT = Object.fromEntries(
  ['fired', 'resolved', 'acked', 'unacked', 'silenced', 'unsilenced'].map((k) => [k, t(`projects.event.${k}`)]),
)
const past = useAlertHistory(() => ({ project: id.value }))
const history = computed(() => past.items.value.slice(0, 14))
// How many in a week, only if the loaded history covers a week
const WEEK = 7 * 86_400_000
const firedWeek = computed(() => {
  const from = Date.now() - WEEK
  const list = past.items.value
  return past.next.value && list.at(-1)?.ts > from ? null : list.filter((e) => e.type === 'fired' && e.ts > from).length
})
const sameDay = (ms) => new Date(ms).toDateString() === new Date().toDateString()
</script>

<template>
  <div class="ptab">
    <section class="ptab__section palerts__first">
      <header class="ptab__section-head">
        <h2>{{ t('projects.alerts.now') }}</h2>
        <UiSegmented v-if="own.length" v-model="filter" :options="filterOptions" size="sm" :label="t('projects.containers.state')" />
        <UiButton v-if="al.canRule(project.id)" variant="ghost" size="sm" @click="editRule(null)"><Plus />{{ t('projects.alerts.newRule') }}</UiButton>
      </header>
      <ActiveAlertList v-if="shown.length" :alerts="shown" @open="openDetails" @silence="silenceAlert" />
      <UiNothing v-else-if="own.length" :text="t('projects.alerts.noneInState')" @reset="filter = 'all'" />
      <UiEmpty v-else compact :icon="CircleCheck" tone="ok" :title="t('alerts.view.calmTitle')" :text="t('projects.alerts.noneFiring')" />
    </section>

    <p v-if="error" class="palerts__err" role="alert">{{ error }}</p>

    <div class="palerts__grid">
      <section v-if="al.seesNotify.value" class="ptab__section">
        <header class="ptab__section-head">
          <h2>{{ t('projects.alerts.routesTitle') }}</h2>
          <UiLinkMore to="/notifications?tab=routes">{{ t('projects.alerts.routes') }}</UiLinkMore>
        </header>
        <ul class="ptab__list">
          <li v-for="r in routes" :key="r.id" class="rt" :class="{ 'is-off': r.enabled === false }">
            <div class="rt__main">
              <strong>{{ r.name }}</strong>
              <span class="rt__match">
                <code v-for="m in r.matchers" :key="m.label + m.value">{{ matcherText(m) }}</code>
                <em v-if="r.scope === 'all'">{{ t('projects.alerts.allProjects') }}</em>
              </span>
            </div>
            <span class="rt__ch">
              <ChannelBadge v-for="c in r.channelObjs" :key="c.id" :channel="c" compact />
            </span>
          </li>
          <li class="rt is-fallback">
            <div class="rt__main">
              <strong>{{ fallback.name }}</strong>
              <span class="rt__match"><em>{{ t('projects.alerts.fallback') }}</em></span>
            </div>
            <span class="rt__ch">
              <ChannelBadge v-for="c in fallback.channelObjs" :key="c.id" :channel="c" compact />
            </span>
          </li>
        </ul>
      </section>

      <section class="ptab__section">
        <header class="ptab__section-head">
          <h2>{{ t('projects.alerts.silences') }}</h2>
        </header>
        <ul v-if="silences.length" class="ptab__list">
          <li v-for="s in silences" :key="s.id" class="sil">
            <div class="sil__main">
              <span class="sil__match">
                <code v-for="m in s.matchers" :key="m.label + m.value">{{ matcherText(m) }}</code>
              </span>
              <p>{{ s.comment || t('projects.alerts.noComment') }}</p>
              <small class="tnum">
                {{ s.author }} ·
                <template v-if="s.planned">{{ t('projects.alerts.silencePlanned', { from: stamp(s.startsAt), to: stamp(s.endsAt) }) }}</template>
                <template v-else>{{ t('projects.alerts.silenceLeft', { left: left(s.endsAt), to: stamp(s.endsAt) }) }}</template>
              </small>
            </div>
            <UiButton v-if="al.canAct(project.id)" variant="quiet" size="sm" @click="run(() => al.expireSilence(s.src))">{{ t('projects.alerts.expire') }}</UiButton>
          </li>
        </ul>
        <UiAddTile
          v-if="al.canAct(project.id)"
          class="palerts__fill"
          :title="t('projects.alerts.silenceProject')"
          :text="t('projects.alerts.noSilences')"
          @add="newSilence([{ label: 'project', op: '=', value: project.id }])"
        />
        <UiEmpty v-else-if="!silences.length" compact class="palerts__fill" :icon="BellOff" :title="t('alerts.view.silencesEmptyTitle')" />
      </section>
    </div>

    <section class="ptab__section">
      <header class="ptab__section-head">
        <h2>{{ t('projects.alerts.history') }}</h2>
        <p v-if="firedWeek != null" class="tnum">
          {{ t('projects.alerts.firedWeek', firedWeek) }}
        </p>
        <UiLinkMore to="/alerts?tab=history">{{ t('projects.alerts.fullLog') }}</UiLinkMore>
      </header>
      <ul v-if="history.length" class="ptab__list">
        <li v-for="e in history" :key="e.id" class="hist" :class="`is-${e.type}`">
          <time class="tnum">{{ sameDay(e.ts) ? clock(e.ts) : `${dayShort(e.ts)}, ${clock(e.ts)}` }}</time>
          <span class="hist__dot" />
          <span class="hist__what">
            <strong>{{ e.title || t('projects.event.alert') }}</strong> {{ EVENT_TEXT[e.type] }}<template v-if="e.by"> · {{ e.by }}</template>
          </span>
          <AlertLabels :labels="e.labels ?? {}" :limit="3" class="hist__labels" />
        </li>
      </ul>
      <UiEmpty v-else compact :icon="History" :title="t('alerts.history.emptyTitle')" :text="t('projects.alerts.noHistory')" />
    </section>
  </div>

  <AlertDetails v-model:open="detailsOpen" :alert="details" @silence="silenceAlert" @edit-rule="editRule" />
  <RuleEditor v-model:open="ruleOpen" :rule="ruleEditing" :project="project.id" />
  <SilenceEditor v-model:open="silenceOpen" :silence="silenceEditing" :preset="silencePreset" />
</template>

<style scoped src="./tab.css"></style>
<style scoped>
.palerts__first {
  margin-top: 0;
}

.palerts__grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 0 24px;
}

/* Columns of equal height: the last row stretches the short one */
.palerts__grid .ptab__list:last-child {
  flex: 1;
  display: flex;
  flex-direction: column;
}

.palerts__grid .ptab__list:last-child > :last-child,
.palerts__fill {
  flex: 1 0 auto;
}

.palerts__err {
  font-size: 12.5px;
  color: var(--status-crit);
}

code {
  padding: 1px 6px;
  border-radius: 6px;
  font-family: ui-monospace, 'SF Mono', Menlo, monospace;
  font-size: 11.5px;
  color: var(--color-ink-soft);
  background: var(--active-bg);
}

/* ——— Routes ——— */
.rt {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 16px;
}

.rt.is-off {
  opacity: 0.5;
}

.rt__main {
  display: flex;
  flex-direction: column;
  gap: 5px;
  flex: 1;
  min-width: 0;
}

.rt__main strong {
  font-size: 13.5px;
  font-weight: 500;
}

.rt__match {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}

.rt__match em {
  font-size: 12px;
  font-style: normal;
  color: var(--color-ash-gray);
}

.rt.is-fallback {
  background: var(--surface-card-mist);
}

.rt__ch {
  display: flex;
  gap: 3px;
  flex: none;
}

/* ——— Silences ——— */
.sil {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 12px 12px 16px;
}

.sil__main {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1;
  min-width: 0;
}

.sil__match {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.sil__main p {
  font-size: 13.5px;
}

.sil__main small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

/* ——— History ——— */
.hist {
  display: grid;
  grid-template-columns: 96px 10px minmax(0, auto) minmax(0, 1fr);
  align-items: center;
  gap: 12px;
  padding: 10px 16px;
  font-size: 13px;
}

.hist time {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.hist__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-smoke-gray);
}

.is-fired .hist__dot {
  background: var(--status-crit);
}

.is-resolved .hist__dot {
  background: var(--status-ok);
}

.is-acked .hist__dot {
  background: var(--series-1);
}

.hist__what strong {
  font-weight: 500;
}

.hist__labels {
  justify-self: end;
}

@container (max-width: 900px) {
  .palerts__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@container (max-width: 640px) {
  .hist {
    grid-template-columns: 74px 10px minmax(0, 1fr);
  }

  .hist__labels {
    grid-column: 3;
    justify-self: start;
  }
}
</style>
