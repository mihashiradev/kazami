<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Ban, KeyRound, Link2, Plus, RotateCcw, Server, Trash2 } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import TelemetryControls from '@/components/widgets/TelemetryControls.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiTag from '@/components/ui/UiTag.vue'
import Sparkline from '@/components/charts/Sparkline.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import KindBadge from '@/components/sources/KindBadge.vue'
import BindSourceModal from '@/components/sources/BindSourceModal.vue'
import AddSourceWizard from '@/components/sources/AddSourceWizard.vue'
import TokenModal from '@/components/sources/TokenModal.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { useSources } from '@/composables/useSources'
import { KINDS } from '@/data/sourcesMock'
import { projectById } from '@/lib/fleet'
import { normalize } from '@/lib/format'
import { SOURCE_STATUS, lastSeen, rate, richText, seriesCount, seriesText, signalLabel } from '@/lib/sources'
import { localeTag, t } from '@/i18n'

// Sources: everything that sends telemetry to the hub besides Kazami agents.
const route = useRoute()
const router = useRouter()
const tel = useTelemetry()
const src = useSources()

const TABS = ['sources', 'tokens']
const tab = computed({
  get: () => (TABS.includes(route.query.tab) ? route.query.tab : 'sources'),
  set: (v) => router.replace({ query: { ...route.query, tab: v === 'sources' ? undefined : v } }),
})
const activeTokens = computed(() => src.state.tokens.filter((x) => !x.revoked))
const tabs = computed(() => [
  { value: 'sources', label: t('sources.list.tabSources', { n: src.counts.value.all }) },
  { value: 'tokens', label: t('sources.list.tabTokens', { n: activeTokens.value.length }) },
])

// ——— Summary ———
const sumSeries = (key) => {
  const p = tel.period.value.points
  return Array.from({ length: p }, (_, i) => src.sources.value.reduce((a, s) => a + (src.rates.value[s.id]?.[key][i] ?? 0), 0))
}
const pointsTrend = computed(() => sumSeries('points'))
const linesTrend = computed(() => sumSeries('lines'))
const unbound = computed(() => src.sources.value.filter((s) => s.status === 'unknown'))
const unboundSeries = computed(() => unbound.value.reduce((a, s) => a + s.series, 0))
const problems = computed(() => src.sources.value.filter((s) => s.status === 'stale' || s.status === 'error'))

// Ingest chart: the five largest sources and "others"
const signal = ref('points')
const chart = computed(() => {
  const key = signal.value
  const per = key === 'points' ? 'pointsPerSec' : 'linesPerSec'
  const ranked = src.sources.value.filter((s) => s[per] > 0).sort((a, b) => b[per] - a[per])
  const top = ranked.slice(0, 5)
  const rest = ranked.slice(5)
  const series = top.map((s) => ({ name: s.name, values: src.rates.value[s.id][key] }))
  if (rest.length) {
    series.push({
      name: t('sources.list.others', { n: rest.length }),
      values: Array.from({ length: tel.period.value.points }, (_, i) => rest.reduce((a, s) => a + (src.rates.value[s.id][key][i] ?? 0), 0)),
    })
  }
  return series
})

const chartColors = computed(() => chart.value.map((c, i) => (i < 5 ? `var(--series-${i + 1})` : 'var(--color-ash-gray)')))

// ——— List ———
const state = computed({
  get: () => (['all', 'problems', 'unknown', 'paused'].includes(route.query.state) ? route.query.state : 'all'),
  set: (v) => router.replace({ query: { ...route.query, state: v === 'all' ? undefined : v } }),
})
const kind = ref('all')
const query = ref('')
const states = computed(() => [
  { value: 'all', label: t('common.all') },
  { value: 'problems', label: t('sources.list.stateProblems', { n: problems.value.length }) },
  { value: 'unknown', label: t('sources.list.stateUnbound', { n: unbound.value.length }) },
  { value: 'paused', label: t('sources.list.statePaused', { n: src.counts.value.paused + src.counts.value.revoked }) },
])
const kindOptions = [{ value: 'all', label: t('sources.list.anyKind') }, ...Object.entries(KINDS).map(([value, k]) => ({ value, label: k.label }))]

const RANK = { stale: 0, error: 0, unknown: 1, ok: 2, paused: 3, revoked: 3 }
const list = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return src.sources.value
    .filter((s) => {
      if (state.value === 'problems') return s.status === 'stale' || s.status === 'error'
      if (state.value === 'unknown') return s.status === 'unknown'
      if (state.value === 'paused') return s.status === 'paused' || s.status === 'revoked'
      return true
    })
    .filter((s) => kind.value === 'all' || s.kind === kind.value)
    .filter((s) => {
      const hay = normalize(`${s.name} ${s.addr} ${s.tags.join(' ')} ${Object.values(s.resource).join(' ')} ${projectById(s.project)?.name ?? ''}`)
      return tokens.every((x) => hay.includes(x))
    })
    .sort((a, b) => RANK[a.status] - RANK[b.status] || b.series + b.linesPerSec * 100 - (a.series + a.linesPerSec * 100))
})

const mainRate = (s) => (s.pointsPerSec ? { v: s.pointsPerSec, unit: t('sources.units.points'), key: 'points' } : { v: s.linesPerSec, unit: t('sources.units.lines'), key: 'lines' })

// ——— Actions ———
const bindOpen = ref(false)
const bindSource = ref(null)
function bind(s) {
  bindSource.value = s
  bindOpen.value = true
}
const confirmReject = ref(null)
const wizardOpen = ref(route.query.add === '1')
const tokenOpen = ref(false)
const confirmToken = ref(null)

const usage = (id) => src.tokenUsage.value[id] ?? []
const usedText = (tk) => {
  if (tk.revoked) return t('sources.tokens.revoked')
  const live = usage(tk.id).filter((s) => s.status !== 'stale')
  if (live.length) return t('sources.seen.now')
  if (tk.lastUsedMin == null) return t('sources.tokens.neverUsed')
  if (tk.lastUsedMin < 60) return t('format.minAgo', { n: tk.lastUsedMin })
  if (tk.lastUsedMin < 1440) return t('format.hAgo', { n: Math.round(tk.lastUsedMin / 60) })
  return t('format.dAgo', { n: Math.round(tk.lastUsedMin / 1440) })
}
const date = (iso) => new Date(iso).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric' })
</script>

<template>
  <PageTopBar :title="t('sources.title')">
    <TelemetryControls class="hide-sm" />
    <UiButton v-if="tab === 'tokens'" variant="primary" size="sm" @click="tokenOpen = true">
      <KeyRound />
      <span class="hide-sm">{{ t('sources.tokens.new') }}</span>
    </UiButton>
    <UiButton v-else variant="primary" size="sm" @click="wizardOpen = true">
      <Plus />
      <span class="hide-sm">{{ t('sources.connect') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="srcs">
    <header class="srcs__head">
      <h1>{{ t('sources.title') }}</h1>
      <p>{{ t('sources.list.intro') }}</p>
    </header>

    <div class="srcs__stats">
      <div class="sstat">
        <span>{{ t('sources.signal.metricsTitle') }}</span>
        <b class="tnum">{{ rate(src.totals.value.points) }} <small>{{ t('sources.units.points') }}</small></b>
        <Sparkline :values="pointsTrend" :width="120" :height="26" class="sstat__spark" />
      </div>
      <div class="sstat">
        <span>{{ t('sources.signal.logsTitle') }}</span>
        <b class="tnum">{{ rate(src.totals.value.lines) }} <small>{{ t('sources.units.lines') }}</small></b>
        <Sparkline :values="linesTrend" :width="120" :height="26" class="sstat__spark" />
      </div>
      <div class="sstat">
        <span>{{ t('sources.activeSeries') }}</span>
        <b class="tnum">{{ seriesText(src.totals.value.series) }}</b>
        <small v-if="unboundSeries" class="sstat__note is-warn tnum">{{ t('sources.list.fromUnbound', { n: seriesText(unboundSeries) }) }}</small>
        <small v-else class="sstat__note">{{ t('sources.list.allBound') }}</small>
      </div>
      <RouterLink to="/hosts" class="sstat sstat--link">
        <span><Server :size="13" /> {{ t('sources.list.agents') }}</span>
        <b class="tnum">{{ src.agents.value.online }} <small>{{ t('sources.list.agentsOnline', { total: src.agents.value.total }) }}</small></b>
        <small class="sstat__note">{{ t('sources.list.agentsNote') }}</small>
      </RouterLink>
    </div>

    <!-- Unlinked: need action -->
    <section v-if="unbound.length" class="unbound">
      <header>
        <UiStatusDot status="warn" />
        <h2>{{ t('sources.list.unboundTitle', unbound.length) }}</h2>
        <p>{{ t('sources.list.unboundText') }}</p>
      </header>
      <ul>
        <li v-for="s in unbound" :key="s.id">
          <RouterLink :to="`/sources/${s.id}`" class="unbound__name">
            <b>{{ s.name }}</b>
            <span class="tnum">{{ s.addr }}</span>
          </RouterLink>
          <KindBadge :kind="s.kind" />
          <span class="unbound__meta tnum">
            {{ seriesCount(s.series) }} · {{ t('sources.since', { date: date(s.firstSeen) }) }}
            <template v-if="s.token"> · {{ t('sources.list.viaToken', { name: s.token.name }) }}</template>
          </span>
          <span class="unbound__tags"><UiTag v-for="tag in s.tags" :key="tag" :tag="tag" /></span>
          <span class="unbound__actions">
            <UiButton variant="primary" size="sm" @click="bind(s)"><Link2 />{{ t('sources.actions.bind') }}</UiButton>
            <UiButton v-if="confirmReject !== s.id" variant="quiet" size="sm" :title="t('sources.actions.reject')" icon-only @click="confirmReject = s.id"><Ban /></UiButton>
            <UiButton v-else variant="ghost" size="sm" @click="src.reject(s.id)">{{ t('sources.actions.rejectConfirm') }}</UiButton>
          </span>
        </li>
      </ul>
    </section>

    <div class="srcs__toolbar">
      <UiSegmented v-model="tab" :options="tabs" size="sm" :label="t('sources.section')" />
    </div>

    <!-- Sources -->
    <template v-if="tab === 'sources'">
      <section class="ingest">
        <header>
          <h2>{{ t('sources.list.ingestTitle') }}</h2>
          <UiSegmented
            v-model="signal"
            :options="[
              { value: 'points', label: t('sources.list.chartPoints') },
              { value: 'lines', label: t('sources.list.chartLines') },
            ]"
            size="sm"
            :label="t('sources.list.signal')"
          />
        </header>
        <TimeChart :series="chart" :colors="chartColors" :labels="tel.axisLabels.value" stacked fill="all" :decimals="0" :height="180" />
        <ul class="ingest__legend">
          <li v-for="(c, i) in chart" :key="c.name"><i :style="{ background: chartColors[i] }" />{{ c.name }}</li>
        </ul>
      </section>

      <div class="srcs__filters">
        <UiSegmented v-model="state" :options="states" size="sm" :label="t('sources.list.state')" />
        <UiSelect v-model="kind" :options="kindOptions" size="sm" />
        <UiSearchInput v-model="query" :placeholder="t('sources.list.searchPlaceholder')" class="srcs__search" />
      </div>

      <div class="stable" role="table">
        <div class="stable__head" role="row">
          <span>{{ t('sources.list.colSource') }}</span>
          <span>{{ t('sources.list.colKind') }}</span>
          <span>{{ t('sources.list.colProject') }}</span>
          <span class="is-num">{{ t('sources.list.colSeries') }}</span>
          <span class="is-num">{{ t('sources.list.colRate') }}</span>
          <span>{{ t('sources.list.colData') }}</span>
        </div>
        <RouterLink v-for="s in list" :key="s.id" :to="`/sources/${s.id}`" class="srow" :class="`is-${s.status}`" role="row">
          <span class="srow__name">
            <UiStatusDot :status="SOURCE_STATUS[s.status].dot" />
            <span>
              <b>{{ s.name }}</b>
              <small class="tnum">{{ s.addr }} · {{ s.signals.map(signalLabel).join(', ') }}</small>
            </span>
          </span>
          <span><KindBadge :kind="s.kind" :transport="s.transport" /></span>
          <span class="srow__project">
            <template v-if="s.project">
              <UiLetterBadge :letter="projectById(s.project).letter" :tint="projectById(s.project).tint" size="xs" />
              {{ projectById(s.project).name }}
            </template>
            <button v-else type="button" class="srow__bind" @click.prevent="bind(s)"><Link2 :size="13" />{{ t('sources.actions.bind') }}</button>
          </span>
          <span class="is-num tnum">{{ s.series ? seriesText(s.series) : '—' }}</span>
          <span class="srow__rate is-num">
            <Sparkline :values="src.rates.value[s.id][mainRate(s).key]" :width="64" :height="20" />
            <span v-if="s.status === 'stale' || s.status === 'paused' || s.status === 'revoked'" class="tnum">— <small>{{ mainRate(s).unit }}</small></span>
            <span v-else class="tnum">{{ rate(mainRate(s).v) }} <small>{{ mainRate(s).unit }}</small></span>
          </span>
          <span class="srow__seen">
            <UiBadge v-if="s.status !== 'ok' && s.status !== 'unknown'" :tone="SOURCE_STATUS[s.status].tone">{{ SOURCE_STATUS[s.status].label }}</UiBadge>
            <small>{{ lastSeen(s) }}</small>
          </span>
        </RouterLink>
        <p v-if="!list.length" class="srcs__empty">{{ t('sources.list.empty') }}</p>
      </div>

      <p v-if="src.state.rejected.length" class="srcs__rejected">
        {{ t('sources.list.rejected', src.state.rejected.length) }}
        <button type="button" @click="src.restoreRejected()"><RotateCcw :size="12" />{{ t('sources.actions.restore') }}</button>
      </p>
    </template>

    <!-- Ingest keys -->
    <template v-else>
      <p class="srcs__hint">
        <template v-for="(part, i) in richText('sources.tokens.hint', { header: 'Authorization: Bearer' })" :key="i"><code v-if="part.code">{{ part.code }}</code><template v-else>{{ part.text }}</template></template>
      </p>
      <ul class="tokens">
        <li v-for="tk in src.state.tokens" :key="tk.id" class="tok" :class="{ 'is-revoked': tk.revoked }">
          <KeyRound :size="16" class="tok__icon" />
          <div class="tok__main">
            <b>{{ tk.name }}</b>
            <small class="tnum">
              <code>{{ tk.prefix }}…</code> · {{ t('sources.tokens.created', { date: date(tk.createdAt) }) }} · {{ usedText(tk) }}
            </small>
          </div>
          <span class="tok__project">
            <template v-if="tk.project">
              <UiLetterBadge :letter="projectById(tk.project).letter" :tint="projectById(tk.project).tint" size="xs" />
              {{ projectById(tk.project).name }}
            </template>
            <span v-else class="tok__none">{{ t('sources.tokens.noProject') }}</span>
          </span>
          <span class="tok__users">
            <RouterLink v-for="s in usage(tk.id)" :key="s.id" :to="`/sources/${s.id}`" class="k-chip">{{ s.name }}</RouterLink>
            <small v-if="!usage(tk.id).length">{{ t('sources.tokens.unused') }}</small>
          </span>
          <span class="tok__actions">
            <template v-if="!tk.revoked">
              <UiButton v-if="confirmToken !== tk.id" variant="quiet" size="sm" @click="confirmToken = tk.id">{{ t('sources.tokens.revoke') }}</UiButton>
              <UiButton v-else variant="primary" size="sm" @click="(src.revokeToken(tk.id), (confirmToken = null))">
                {{ usage(tk.id).length ? t('sources.tokens.revokeConfirm', usage(tk.id).length) : t('sources.tokens.revoke') }}
              </UiButton>
            </template>
            <UiButton v-else variant="quiet" size="sm" :title="t('common.delete')" icon-only @click="src.removeToken(tk.id)"><Trash2 /></UiButton>
          </span>
        </li>
      </ul>
    </template>
  </div>

  <BindSourceModal v-model:open="bindOpen" :source="bindSource" />
  <AddSourceWizard v-model:open="wizardOpen" />
  <TokenModal v-model:open="tokenOpen" />
</template>

<style scoped>
.srcs {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.srcs__head h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.srcs__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

/* ——— Summary ——— */
.srcs__stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin: 20px 0;
}

.sstat {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  padding: 14px 16px;
  border-radius: 16px;
  color: inherit;
  text-decoration: none;
  background: var(--surface-card-mist);
}

.sstat > span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.sstat b {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.5px;
}

.sstat b small {
  font-size: 12.5px;
  font-weight: 400;
  letter-spacing: 0;
  color: var(--color-slate-gray);
}

.sstat__spark {
  position: absolute;
  top: 14px;
  right: 14px;
  opacity: 0.7;
}

.sstat__note {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.sstat__note.is-warn {
  color: #b7791f;
}

.sstat--link {
  transition: background 0.15s;
}

.sstat--link:hover {
  background: var(--active-bg);
}

/* ——— Unlinked ——— */
.unbound {
  margin-bottom: 20px;
  padding: 16px 18px 8px;
  border-radius: 18px;
  background: color-mix(in srgb, var(--status-warn) 8%, transparent);
}

.unbound header {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 2px 10px;
  align-items: center;
}

.unbound h2 {
  font-size: 14.5px;
  font-weight: 500;
}

.unbound header p {
  grid-column: 2;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.unbound ul {
  margin: 10px 0 0;
  padding: 0;
  list-style: none;
}

.unbound li {
  display: grid;
  grid-template-columns: minmax(160px, 1.2fr) auto minmax(0, 1.6fr) minmax(0, 1fr) auto;
  gap: 12px;
  align-items: center;
  padding: 10px 0;
  border-top: 1px solid rgb(0 0 0 / 0.06);
}

.unbound__name {
  display: flex;
  flex-direction: column;
  min-width: 0;
  color: inherit;
  text-decoration: none;
}

.unbound__name b {
  font-size: 13.5px;
  font-weight: 500;
}

.unbound__name span,
.unbound__meta {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.unbound__meta {
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.unbound__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.unbound__actions {
  display: flex;
  gap: 4px;
}

.srcs__toolbar {
  margin-bottom: 14px;
}

/* ——— Chart ——— */
.ingest {
  margin-bottom: 18px;
  padding: 16px 16px 8px;
  border-radius: 18px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.ingest header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin: 0 4px 12px;
}

.ingest__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
  margin: 6px 4px 6px;
  padding: 0;
  list-style: none;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.ingest__legend li {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.ingest__legend i {
  width: 10px;
  height: 10px;
  border-radius: 3px;
}

.ingest h2 {
  font-size: 14px;
  font-weight: 500;
}

/* ——— Table ——— */
.srcs__filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.srcs__search {
  flex: 0 1 280px;
  margin-left: auto;
}

.stable {
  border-radius: 16px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  overflow: hidden;
}

.stable__head,
.srow {
  display: grid;
  grid-template-columns: minmax(200px, 2fr) 150px minmax(110px, 1fr) 80px 190px minmax(120px, 1fr);
  gap: 14px;
  align-items: center;
  padding: 0 16px;
}

.stable__head {
  height: 38px;
  font-size: 12px;
  color: var(--color-slate-gray);
  background: var(--color-fog-white);
}

.is-num {
  justify-content: flex-end;
  text-align: right;
}

.srow {
  min-height: 56px;
  border-top: 1px solid var(--border-hairline);
  font-size: 13px;
  color: inherit;
  text-decoration: none;
  transition: background 0.15s;
}

.srow:hover {
  background: var(--hover-bg);
}

.srow.is-paused,
.srow.is-revoked {
  color: var(--color-slate-gray);
}

.srow__name {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.srow__name > span:last-child {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.srow__name b {
  overflow: hidden;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.srow__name small {
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.srow__project {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.srow__bind {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 9px;
  border-radius: 9999px;
  font-size: 12px;
  color: #8a5a12;
  background: color-mix(in srgb, var(--status-warn) 16%, transparent);
}

.srow__bind:hover {
  background: color-mix(in srgb, var(--status-warn) 26%, transparent);
}

.srow__rate {
  display: flex;
  align-items: center;
  gap: 10px;
}

.srow__rate small,
.srow__seen small {
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.srow__seen {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.srcs__empty {
  padding: 24px 16px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.srcs__rejected {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 12px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.srcs__rejected button {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--color-ink-black);
}

/* ——— Keys ——— */
.srcs__hint {
  margin-bottom: 12px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.srcs__hint code,
.tok code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.tokens {
  margin: 0;
  padding: 0;
  list-style: none;
  border-radius: 16px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.tok {
  display: grid;
  grid-template-columns: auto minmax(200px, 1.6fr) minmax(110px, 0.8fr) minmax(0, 1.4fr) auto;
  gap: 14px;
  align-items: center;
  padding: 14px 16px;
}

.tok + .tok {
  border-top: 1px solid var(--border-hairline);
}

.tok.is-revoked .tok__main,
.tok.is-revoked .tok__project,
.tok.is-revoked .tok__users {
  opacity: 0.5;
}

.tok__icon {
  color: var(--color-slate-gray);
}

.tok__main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.tok__main b {
  font-size: 13.5px;
  font-weight: 500;
}

.tok__main small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.tok__project {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}

.tok__none {
  font-size: 12px;
  color: #b7791f;
}

.tok__users {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.tok__users .k-chip {
  text-decoration: none;
}

.tok__users small {
  font-size: 12px;
  color: var(--color-ash-gray);
}

@container (max-width: 1100px) {
  .stable__head,
  .srow {
    grid-template-columns: minmax(180px, 2fr) 130px minmax(100px, 1fr) 150px;
  }

  .stable__head > :nth-child(4),
  .srow > :nth-child(4),
  .stable__head > :nth-child(6),
  .srow > :nth-child(6) {
    display: none;
  }

  .unbound li {
    grid-template-columns: minmax(0, 1fr) auto auto;
  }

  .unbound__meta,
  .unbound__tags {
    display: none;
  }

  .tok {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .tok__project,
  .tok__users {
    display: none;
  }
}

@container (max-width: 640px) {
  .srcs__stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .sstat__spark {
    display: none;
  }

  .stable__head {
    display: none;
  }

  .srow {
    grid-template-columns: minmax(0, 1fr) auto;
    padding: 10px 14px;
  }

  .srow > :nth-child(2),
  .srow > :nth-child(3) {
    display: none;
  }

  .srow__rate :deep(svg) {
    display: none;
  }

  .srcs__search {
    flex: 1 1 100%;
    margin-left: 0;
  }
}
</style>
