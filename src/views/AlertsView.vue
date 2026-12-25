<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { BellOff, Copy, Pencil, Plus, ShieldCheck, Trash2 } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import AlertLabels from '@/components/alerts/AlertLabels.vue'
import AlertDetails from '@/components/alerts/AlertDetails.vue'
import ActiveAlertList from '@/components/alerts/ActiveAlertList.vue'
import RuleEditor from '@/components/alerts/RuleEditor.vue'
import SilenceEditor from '@/components/alerts/SilenceEditor.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import { useAlertHistory, useAlerting } from '@backend/alerting'
import { useAction } from '@/composables/useAction'
import { useOrganizations } from '@/composables/useOrganizations'
import { useProjectScope } from '@/composables/useProjectScope'
import { matcherText, ruleText, ruleWhen, severityInfo } from '@/lib/alerting'
import { duration, normalize } from '@/lib/format'
import { clock, dayShort, stamp } from '@/lib/time'
import { t } from '@/i18n'

// Alerts: what is firing now, rules, silences and history.
const route = useRoute()
const router = useRouter()
const al = useAlerting()
const { busy, error, run } = useAction()

const TABS = ['active', 'rules', 'silences', 'history']
const tab = computed({
  get: () => (TABS.includes(route.query.tab) ? route.query.tab : 'active'),
  set: (v) => router.replace({ query: { ...route.query, tab: v === 'active' ? undefined : v } }),
})

// ——— Selected project ———
const { project, inScope } = useProjectScope()
const active = computed(() => al.active.value.filter((a) => inScope(al.projectOf(a.labels))))
// Shared rules and silences apply to this project too; others are those limited to another project or its host
const ownRules = computed(() => al.state.rules.filter((r) => !r.project || inScope(r.project)))
const ownSilences = computed(() =>
  al.state.silences.filter((s) =>
    s.matchers.every((m) => m.op !== '=' || !['project', 'host'].includes(m.label) || inScope(m.label === 'project' ? m.value : al.hostProject(m.value))),
  ),
)

// ——— Counters ———
const firing = computed(() => active.value.filter((a) => a.status === 'firing'))
const counts = computed(() => {
  const c = { firing: 0, pending: 0, acked: 0, silenced: 0 }
  for (const a of active.value) c[a.status]++
  return c
})
const critical = computed(() => firing.value.filter((a) => a.rule.severity === 'critical').length)
const activeSilences = computed(() => ownSilences.value.filter((s) => al.silenceActive(s)))

const tabs = computed(() => [
  { value: 'active', label: t('alerts.view.tabs.active', { n: active.value.length }) },
  { value: 'rules', label: t('alerts.view.tabs.rules', { n: ownRules.value.length }) },
  { value: 'silences', label: t('alerts.view.tabs.silences', { n: activeSilences.value.length }) },
  { value: 'history', label: t('alerts.view.tabs.history') },
])

// ——— Active ———
const query = ref('')
const status = ref('all')
const severity = ref('all')
const STATUS_ORDER = { firing: 0, pending: 1, acked: 2, silenced: 3 }
const SEV_ORDER = { critical: 0, warning: 1, info: 2 }

const tokens = computed(() => normalize(query.value.trim()).split(/\s+/).filter(Boolean))
const matchesQuery = (hay) => tokens.value.every((tok) => normalize(hay).includes(tok))

const shown = computed(() =>
  active.value
    .filter((a) => status.value === 'all' || a.status === status.value)
    .filter((a) => severity.value === 'all' || a.rule.severity === severity.value)
    .filter((a) => matchesQuery(`${a.rule.name} ${Object.values(a.labels).join(' ')}`))
    .sort(
      (a, b) =>
        STATUS_ORDER[a.status] - STATUS_ORDER[b.status] ||
        SEV_ORDER[a.rule.severity] - SEV_ORDER[b.rule.severity] ||
        a.since - b.since,
    ),
)
const channelsOf = (ids) => ids.map((id) => al.state.channels.find((c) => c.id === id)).filter(Boolean)

const detailsOpen = ref(false)
const detailsKey = ref(null)
const details = computed(() => al.active.value.find((a) => a.key === detailsKey.value) ?? null)
function openDetails(a) {
  detailsKey.value = a.key
  detailsOpen.value = true
}
// Link from a notification: ?org=…&alert=…. If the alert has already ended, show the history
useOrganizations()
  .follow(route.query.org)
  .then((leaving) => {
    if (leaving) return
    const key = route.query.alert
    const stop = watch(
      al.ready,
      (ready) => {
        if (!ready) return
        queueMicrotask(() => stop())
        const a = key && al.active.value.find((x) => x.key === key)
        if (a) openDetails(a)
        if (route.query.org || key) router.replace({ query: { ...route.query, org: undefined, alert: undefined, ...(key && !a && { tab: 'history' }) } })
      },
      { immediate: true },
    )
  })
  .catch((e) => (error.value = e.text ?? String(e)))

// ——— Rules ———
const ruleOpen = ref(false)
const ruleEditing = ref(null)
function editRule(r = null) {
  ruleEditing.value = r
  detailsOpen.value = false
  ruleOpen.value = true
}
function duplicateRule(r) {
  run(() => al.saveRule({ ...JSON.parse(JSON.stringify(r)), id: undefined, name: t('alerts.view.copyName', { name: r.name }), enabled: false }))
}
const confirmDelete = ref(null)
const firingByRule = computed(() => {
  const out = {}
  for (const a of active.value) {
    out[a.ruleId] ??= { firing: 0, pending: 0 }
    if (a.state === 'firing') out[a.ruleId].firing++
    else out[a.ruleId].pending++
  }
  return out
})
const rules = computed(() =>
  ownRules.value
    .filter((r) => matchesQuery(`${r.name} ${ruleText(r)}`))
    .sort((a, b) => Number(!!a.builtIn) - Number(!!b.builtIn) || Number(b.enabled) - Number(a.enabled) || SEV_ORDER[a.severity] - SEV_ORDER[b.severity]),
)
const ruleChannels = (r) => channelsOf(al.ruleChannels(r))
const mayRule = computed(() => al.ruleScopes.value.length > 0)
const scopeOf = (r) => al.ruleScopes.value.find((s) => s.value === r.project)?.label ?? r.project

// ——— Silences ———
const silenceOpen = ref(false)
const silenceEditing = ref(null)
const silencePreset = ref(null)
function newSilence(preset = null) {
  silenceEditing.value = null
  silencePreset.value = preset
  silenceOpen.value = true
}
function silenceAlert(a) {
  // By default we silence exactly this alert on this object
  const keys = ['alertname', 'host', 'container', 'service', 'mount'].filter((k) => a.labels[k])
  newSilence(keys.map((k) => ({ label: k, op: '=', value: a.labels[k] })))
}
function editSilence(s) {
  silenceEditing.value = s
  silencePreset.value = null
  silenceOpen.value = true
}
const silences = computed(() => {
  const now = Date.now()
  return ownSilences.value
    .map((s) => ({ ...s, src: s, state: s.endsAt <= now ? 'expired' : s.startsAt > now ? 'planned' : 'active' }))
    .sort((a, b) => (a.state === 'expired') - (b.state === 'expired') || b.startsAt - a.startsAt)
})
const silencedCount = (s) => al.active.value.filter((a) => a.silence?.id === s.id).length
/** The project the silence is limited to: rights depend on it */
const silenceProject = (s) => s.matchers.find((m) => m.label === 'project' && m.op === '=')?.value ?? null
const left = (ms) => duration(Math.max(1, Math.round((ms - Date.now()) / 60000)))

// ——— History ———
const historyKind = ref('all')
const HISTORY_TEXT = Object.fromEntries(
  ['fired', 'resolved', 'acked', 'unacked', 'silenced', 'unsilenced', 'test'].map((k) => [k, t(`alerts.history.event.${k}`)]),
)
const STATUS_OPTIONS = [
  { value: 'all', label: t('common.all') },
  ...['firing', 'pending', 'acked', 'silenced'].map((v) => ({ value: v, label: t(`alerts.view.stat.${v}`) })),
]
const SEVERITY_OPTIONS = [
  { value: 'all', label: t('alerts.severity.any') },
  { value: 'critical', label: t('alerts.severity.critical') },
  { value: 'warning', label: t('alerts.severity.warningShort') },
]
const HISTORY_OPTIONS = [
  { value: 'all', label: t('alerts.history.all') },
  { value: 'fired', label: t('alerts.history.fired') },
  { value: 'actions', label: t('alerts.history.actions') },
]
const WHO = { all: '', fired: 'alerts', actions: 'people' }
const past = useAlertHistory(() => (tab.value === 'history' ? { who: WHO[historyKind.value], project: project.value?.id } : null))
const historyRows = computed(() => past.items.value.filter((e) => matchesQuery(`${e.title} ${e.comment ?? ''} ${Object.values(e.labels ?? {}).join(' ')}`)))
// Split by day
const historyDays = computed(() => {
  const days = []
  for (const e of historyRows.value) {
    const d = dayShort(e.ts)
    if (days.at(-1)?.day !== d) days.push({ day: d, items: [] })
    days.at(-1).items.push(e)
  }
  return days
})

watch(tab, () => ((query.value = ''), (error.value = ''), (confirmDelete.value = null)))
</script>

<template>
  <PageTopBar :title="t('alerts.title')">
    <UiButton v-if="al.canSilence.value" variant="ghost" size="sm" @click="newSilence()">
      <BellOff />
      <span class="hide-sm">{{ t('alerts.actions.silence') }}</span>
    </UiButton>
    <UiButton v-if="mayRule" variant="primary" size="sm" @click="editRule()">
      <Plus />
      <span class="hide-sm">{{ t('alerts.view.newRule') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="alerts">
    <header class="alerts__head">
      <h1>{{ t('alerts.title') }}</h1>
      <p class="tnum">
        <template v-if="counts.firing && critical">
          {{ t('alerts.view.firingCritical', { firing: t('alerts.view.firing', counts.firing), n: critical }, critical) }}
        </template>
        <template v-else-if="counts.firing">{{ t('alerts.view.firing', counts.firing) }}</template>
        <template v-else>{{ t('alerts.view.calm') }}</template>
        · {{ t('alerts.view.tail', { acked: counts.acked, silenced: counts.silenced }) }}
      </p>
    </header>

    <div class="alerts__stats">
      <button type="button" class="astat is-crit" :class="{ 'is-on': tab === 'active' && status === 'firing' }" @click="(tab = 'active'), (status = status === 'firing' ? 'all' : 'firing')">
        <span>{{ t('alerts.view.stat.firing') }}</span><b class="tnum">{{ counts.firing }}</b>
      </button>
      <button type="button" class="astat is-warn" :class="{ 'is-on': tab === 'active' && status === 'pending' }" @click="(tab = 'active'), (status = status === 'pending' ? 'all' : 'pending')">
        <span>{{ t('alerts.view.stat.pending') }}</span><b class="tnum">{{ counts.pending }}</b>
      </button>
      <button type="button" class="astat" :class="{ 'is-on': tab === 'active' && status === 'acked' }" @click="(tab = 'active'), (status = status === 'acked' ? 'all' : 'acked')">
        <span>{{ t('alerts.view.stat.acked') }}</span><b class="tnum">{{ counts.acked }}</b>
      </button>
      <button type="button" class="astat" :class="{ 'is-on': tab === 'silences' }" @click="tab = 'silences'">
        <span>{{ t('alerts.view.stat.silenced') }}</span><b class="tnum">{{ activeSilences.length }}</b>
      </button>
    </div>

    <div class="alerts__toolbar">
      <UiSegmented v-model="tab" :options="tabs" size="sm" :label="t('alerts.view.tabs.label')" class="alerts__tabs" />
      <UiSearchInput v-if="tab !== 'silences'" v-model="query" :placeholder="tab === 'rules' ? t('alerts.view.searchRules') : t('alerts.view.searchAlerts')" class="alerts__search" />
    </div>

    <p v-if="error || al.failed.value" class="alerts__err" role="alert">{{ error || al.failed.value }}</p>

    <!-- Active -->
    <section v-if="tab === 'active'">
      <div class="alerts__filters">
        <UiSegmented v-model="status" :options="STATUS_OPTIONS" size="sm" :label="t('alerts.view.stateLabel')" />
        <UiSegmented v-model="severity" :options="SEVERITY_OPTIONS" size="sm" :label="t('alerts.severity.label')" />
      </div>

      <ActiveAlertList v-if="shown.length" :alerts="shown" @open="openDetails" @silence="silenceAlert" />
      <div v-else-if="al.ready.value" class="alerts__empty">
        <UiStatusDot status="ok" />
        <p>{{ active.length ? t('alerts.view.emptyFiltered') : t('alerts.view.emptyAll') }}</p>
      </div>
    </section>

    <!-- Rules -->
    <section v-else-if="tab === 'rules'">
      <ul class="rlist">
        <li v-for="r in rules" :key="r.id" class="rrow" :class="{ 'is-off': !r.enabled }">
          <span v-if="r.builtIn" class="rrow__own" :title="t('alerts.builtin.hint')"><ShieldCheck :size="18" /></span>
          <button v-else type="button" class="k-switch" :disabled="busy || !al.canRule(r.project)" :aria-pressed="r.enabled" :title="r.enabled ? t('alerts.view.turnOff') : t('alerts.view.turnOn')" @click="run(() => al.toggleRule(r))"><i /></button>
          <div class="rrow__main" :class="{ 'is-fixed': r.builtIn || !al.canRule(r.project) }" @click="!r.builtIn && al.canRule(r.project) && editRule(r)">
            <div class="rrow__title">
              <strong>{{ r.name }}</strong>
              <UiBadge :tone="severityInfo(r.severity).tone">{{ severityInfo(r.severity).label }}</UiBadge>
              <span v-if="firingByRule[r.id]?.firing" class="rrow__count is-crit tnum">{{ t('alerts.view.firingCount', { n: firingByRule[r.id].firing }) }}</span>
              <span v-if="firingByRule[r.id]?.pending" class="rrow__count is-warn tnum">{{ t('alerts.view.pendingCount', { n: firingByRule[r.id].pending }) }}</span>
            </div>
            <template v-if="r.builtIn">
              <p class="rrow__meta">{{ t('alerts.builtin.hint') }}</p>
            </template>
            <code v-else class="rrow__expr">{{ ruleText(r) }}</code>
            <p v-if="r.error" class="alerts__err">{{ t('alerts.view.ruleError', { error: r.error }) }}</p>
            <p v-if="!r.builtIn" class="rrow__meta">
              {{ ruleWhen(r) }}
              <template v-if="r.project"> · {{ t('alerts.view.onlyProject', { name: scopeOf(r) }) }}</template>
              <template v-if="r.labels.length"> · <span v-for="l in r.labels" :key="l.key" class="k-chip"><b>{{ l.key }}=</b>{{ l.value }}</span></template>
            </p>
          </div>
          <span class="rrow__channels">
            <ChannelBadge v-for="c in ruleChannels(r)" :key="c.id" :channel="c" compact />
          </span>
          <div v-if="!r.builtIn && al.canRule(r.project)" class="rrow__actions">
            <UiButton variant="quiet" size="sm" icon-only :title="t('common.edit')" @click="editRule(r)"><Pencil /></UiButton>
            <UiButton variant="quiet" size="sm" icon-only :title="t('alerts.view.duplicate')" @click="duplicateRule(r)"><Copy /></UiButton>
            <UiButton v-if="confirmDelete !== r.id" variant="quiet" size="sm" icon-only :title="t('common.delete')" @click="confirmDelete = r.id"><Trash2 /></UiButton>
            <UiButton v-else variant="primary" size="sm" :disabled="busy" @click="run(() => al.removeRule(r.id))">{{ t('alerts.view.confirmDelete') }}</UiButton>
          </div>
        </li>
      </ul>
      <p v-if="!rules.length && al.ready.value" class="alerts__muted">{{ t('alerts.view.noRules') }}</p>
    </section>

    <!-- Silences -->
    <section v-else-if="tab === 'silences'">
      <p class="alerts__hint">{{ t('alerts.view.silenceHint') }}</p>
      <ul class="slist">
        <li v-for="s in silences" :key="s.id" class="srow" :class="`is-${s.state}`">
          <BellOff :size="16" class="srow__icon" />
          <div class="srow__main">
            <div class="srow__matchers">
              <span v-for="m in s.matchers" :key="m.label + m.value" class="k-chip">{{ matcherText(m) }}</span>
            </div>
            <p>{{ s.comment }}</p>
            <small class="tnum">
              {{ s.author }} ·
              <template v-if="s.state === 'active'">{{ t('alerts.view.silenceActive', { left: left(s.endsAt), time: stamp(s.endsAt) }) }}</template>
              <template v-else-if="s.state === 'planned'">{{ t('alerts.view.silencePlanned', { from: stamp(s.startsAt), to: stamp(s.endsAt) }) }}</template>
              <template v-else>{{ t('alerts.view.silenceExpired', { time: stamp(s.endsAt) }) }}</template>
              <template v-if="s.state === 'active'"> · {{ t('alerts.view.silencing', silencedCount(s)) }}</template>
            </small>
          </div>
          <div v-if="al.canAct(silenceProject(s))" class="srow__actions">
            <template v-if="s.state !== 'expired'">
              <UiButton variant="ghost" size="sm" @click="editSilence(s.src)">{{ t('alerts.view.extend') }}</UiButton>
              <UiButton variant="ghost" size="sm" :disabled="busy" @click="run(() => al.expireSilence(s.src))">{{ t('alerts.view.expire') }}</UiButton>
            </template>
            <template v-else>
              <UiButton variant="ghost" size="sm" @click="newSilence(s.matchers)">{{ t('alerts.view.repeat') }}</UiButton>
              <UiButton variant="quiet" size="sm" icon-only :title="t('common.delete')" :disabled="busy" @click="run(() => al.removeSilence(s.id))"><Trash2 /></UiButton>
            </template>
          </div>
        </li>
      </ul>
      <UiButton v-if="al.canSilence.value" variant="ghost" class="alerts__add" @click="newSilence()"><Plus />{{ t('alerts.view.newSilence') }}</UiButton>
    </section>

    <!-- History -->
    <section v-else>
      <div class="alerts__filters">
        <UiSegmented v-model="historyKind" :options="HISTORY_OPTIONS" size="sm" :label="t('alerts.history.label')" />
      </div>
      <div v-for="d in historyDays" :key="d.day" class="hday">
        <h3>{{ d.day }}</h3>
        <ul>
          <li v-for="e in d.items" :key="e.id" class="hrow" :class="`is-${e.type}`">
            <time class="tnum">{{ clock(e.ts) }}</time>
            <i class="hrow__dot" />
            <span class="hrow__what">
              <strong>{{ e.title || t('alerts.history.silence') }}</strong>
              {{ HISTORY_TEXT[e.type] }}<template v-if="e.by"> · {{ e.by }}</template><template v-if="e.comment"> · «{{ e.comment }}»</template>
            </span>
            <AlertLabels :labels="e.labels ?? {}" :limit="3" />
          </li>
        </ul>
      </div>
      <p v-if="past.failed.value" class="alerts__err" role="alert">{{ past.failed.value }}</p>
      <p v-else-if="!historyDays.length && past.ready.value" class="alerts__muted">{{ t('alerts.history.empty') }}</p>
      <UiButton v-if="past.next.value" variant="ghost" class="alerts__add" :disabled="past.busy.value" @click="past.more()">{{ t('alerts.history.more') }}</UiButton>
    </section>
  </div>

  <AlertDetails v-model:open="detailsOpen" :alert="details" @silence="silenceAlert" @edit-rule="editRule" />
  <RuleEditor v-model:open="ruleOpen" :rule="ruleEditing" />
  <SilenceEditor v-model:open="silenceOpen" :silence="silenceEditing" :preset="silencePreset" />
</template>

<style scoped>
.alerts {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.alerts__head h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.alerts__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.alerts__stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin: 20px 0;
}

.astat {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  padding: 14px 16px;
  border-radius: 16px;
  text-align: left;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s, background 0.15s;
}

.astat:hover {
  background: var(--active-bg);
}

.astat.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.astat span {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.astat b {
  font-size: 26px;
  font-weight: 500;
  letter-spacing: -0.5px;
}

.astat.is-crit b {
  color: var(--status-crit);
}

.astat.is-warn b {
  color: var(--status-warn);
}

.alerts__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}

.alerts__tabs {
  max-width: 100%;
  overflow-x: auto;
}

.alerts__search {
  flex: 0 1 300px;
}

.alerts__filters {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 12px;
}

.alerts__hint,
.alerts__muted {
  margin-bottom: 12px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.alerts__err {
  margin-bottom: 8px;
  font-size: 12.5px;
  color: var(--status-crit);
}

.rrow .alerts__err {
  margin: 0;
}

.alerts__empty {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 40px 0;
  font-size: 14px;
  color: var(--color-slate-gray);
}

.alerts__add {
  margin-top: 12px;
}

/* ——— Active ——— */
.rlist,
.slist {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  border-radius: 16px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  overflow: hidden;
}

.rrow__channels {
  display: flex;
  gap: 3px;
}

.rrow__actions,
.srow__actions {
  display: flex;
  gap: 2px;
}

/* ——— Rules ——— */
.rrow {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  gap: 14px;
  align-items: center;
  padding: 14px 16px;
}

.rrow.is-off .rrow__main {
  opacity: 0.5;
}

.rrow__main {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
  cursor: pointer;
}

.rrow__main.is-fixed {
  cursor: default;
}

.rrow__own {
  display: grid;
  place-items: center;
  width: 34px;
  color: var(--color-ash-gray);
}

.rrow__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.rrow__title strong {
  font-size: 14px;
  font-weight: 500;
}

.rrow__count {
  font-size: 12px;
}

.rrow__count.is-crit {
  color: var(--status-crit);
}

.rrow__count.is-warn {
  color: var(--status-warn);
}

.rrow__expr {
  overflow: hidden;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--blue-accent);
}

.rrow__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

/* ——— Silences ——— */
.srow {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 14px;
  align-items: center;
  padding: 14px 16px;
}

.srow.is-expired {
  color: var(--color-ash-gray);
}

.srow.is-expired .srow__main {
  opacity: 0.6;
}

.srow__icon {
  color: var(--color-slate-gray);
}

.srow__main {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}

.srow__matchers {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.srow__main p {
  font-size: 13.5px;
}

.srow__main small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

/* ——— History ——— */
.hday + .hday {
  margin-top: 20px;
}

.hday h3 {
  margin-bottom: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.hday ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.hrow {
  display: grid;
  grid-template-columns: 44px 10px minmax(0, auto) minmax(0, 1fr);
  gap: 12px;
  align-items: center;
  padding: 7px 0;
  font-size: 13px;
}

.hrow + .hrow {
  border-top: 1px solid var(--border-hairline);
}

.hrow time {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.hrow__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-ash-gray);
}

.hrow.is-fired .hrow__dot {
  background: var(--status-crit);
}

.hrow.is-resolved .hrow__dot {
  background: var(--status-ok);
}

.hrow__what {
  color: var(--color-slate-gray);
}

.hrow__what strong {
  font-weight: 500;
  color: var(--color-ink-black);
}

@container (max-width: 720px) {
  .alerts__stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .rrow {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .rrow__channels {
    display: none;
  }

  .hrow {
    grid-template-columns: 44px 10px minmax(0, 1fr);
  }

  .hrow .alabels {
    grid-column: 3;
  }
}
</style>
