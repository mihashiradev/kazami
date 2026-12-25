<script setup>
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ScrollText, SlidersHorizontal, TriangleAlert, X } from 'lucide-vue-next'
import { Controls } from '@backend/controls'
import { useLogs } from '@backend/logs'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import LogHistogram from '@/components/logs/LogHistogram.vue'
import LogFacets from '@/components/logs/LogFacets.vue'
import LogList from '@/components/logs/LogList.vue'
import LogDetails from '@/components/logs/LogDetails.vue'
import CountBuilder from '@/components/logs/CountBuilder.vue'
import CountResult from '@/components/logs/CountResult.vue'
import LogSave from '@/components/logs/LogSave.vue'
import LogSaved from '@/components/logs/LogSaved.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { useOrganizations } from '@/composables/useOrganizations'
import { useProjectScope } from '@/composables/useProjectScope'
import { useHotkey, isTypingTarget } from '@/composables/useHotkey'
import { newLogCondition } from '@/lib/alerting'
import { duration, num } from '@/lib/format'
import { equals, fieldText, joinSteps, parseSteps, splitSteps, stepsText } from '@/lib/logSteps'
import { t } from '@/i18n'
import { stamp } from '@/lib/time'

// Log explorer for the whole fleet. All state is in the URL (filters, text, window),
// so a link to "db-01 logs from 08:50 to 09:20, errors only" can be shared,
// and host and container charts lead here with the right window already set.
const route = useRoute()
const router = useRouter()

// Windows that are not opened every time
const LogMetricForm = defineAsyncComponent(() => import('@/components/logs/LogMetricForm.vue'))
const RuleEditor = defineAsyncComponent(() => import('@/components/alerts/RuleEditor.vue'))

const DIMS = ['level', 'type', 'project', 'host', 'name']
// ——— State from the URL ———
const listOf = (v) => (v ? String(v).split(',').filter(Boolean) : [])
const filters = computed(() => Object.fromEntries(DIMS.map((d) => [d, new Set(listOf(route.query[d]))])))
// The project above the menu applies until it or a host is named in the query: a link to another's host must open
const { project: scope } = useProjectScope()
const scoped = computed(() => !!scope.value && !filters.value.project.size && !filters.value.host.size)
const effective = computed(() => (scoped.value ? { ...filters.value, project: new Set([scope.value.id]) } : filters.value))
const text = computed(() => String(route.query.q ?? ''))
// The query is a search and, after |, count steps: "level:error | count by name"
const parts = computed(() => splitSteps(text.value))
const counting = computed(() => !!parts.value.steps)

function setQuery(patch, go = 'replace') {
  const next = { ...route.query, ...patch }
  for (const k of Object.keys(next)) if (next[k] == null || next[k] === '') delete next[k]
  return router[go]({ query: next })
}

const asked = computed(() => ({ from: Number(route.query.from) || 0, to: Number(route.query.to) || 0 }))
const logs = useLogs({ filters: () => effective.value, text: () => parts.value.search, steps: () => parts.value.steps || null, asked: () => asked.value })
// selection is the chosen window; only the part of it from the URL that falls within the current period applies
const { selection, start, end, ready, failed, notes, hist, facets, lines, total, partial, more, counts } = logs
watch(asked, (w) => logs.reach?.(w), { immediate: true })

function setWindow(range) {
  setQuery(range ? { from: String(Math.round(range.from)), to: String(Math.round(range.to)) } : { from: null, to: null })
}

// ——— Filters ———
function toggle(dim, value) {
  const set = new Set(filters.value[dim])
  set.has(value) ? set.delete(value) : set.add(value)
  setQuery({ [dim]: [...set].join(',') })
}
const clearDim = (dim) => setQuery({ [dim]: null })

// ——— Search: text and filters like host:db-01 level:error ———
const KEY_ALIASES = { host: 'host', level: 'level', project: 'project', type: 'type', name: 'name', container: 'name', service: 'name' }
// A known filter at the start of a word: host:db-01 or host:"two words". With a minus (-host:db-01) it is part of the query text
const FILTER = new RegExp(`(^|\\s)(${Object.keys(KEY_ALIASES).join('|')}):((?:"[^"]*"|[^\\s"])+)`, 'i')
const draft = ref(text.value)
watch(text, (v) => (draft.value = v))
let typing
watch(draft, (v) => {
  clearTimeout(typing)
  if (FILTER.test(v) || splitSteps(v).steps != null) return // filters and counting are applied on Enter
  typing = setTimeout(() => v !== text.value && setQuery({ q: v.trim() || null }), 300)
})

function submit() {
  clearTimeout(typing)
  const patch = {}
  const { search, steps } = splitSteps(draft.value)
  const rest = search.replace(new RegExp(FILTER, 'gi'), (all, space, key, value) => {
    const dim = KEY_ALIASES[key.toLowerCase()]
    const set = new Set(patch[dim] ?? filters.value[dim])
    for (const v of value.match(/"[^"]*"|[^,"]+/g) ?? []) if (v !== '""') set.add(v.replaceAll('"', ''))
    patch[dim] = set
    return space
  })
  for (const dim of Object.keys(patch)) patch[dim] = [...patch[dim]].join(',')
  patch.q = joinSteps(rest.trim(), steps) || null
  if (patch.q === (text.value || null)) draft.value = text.value
  setQuery(patch)
}

// ——— Counting ———
// The builder shows the steps from the query line while they are typed; a choice in it runs right away
const typed = computed(() => splitSteps(draft.value))
const steps = computed(() => parseSteps(typed.value.steps ?? ''))
function setSteps(next) {
  draft.value = joinSteps(typed.value.search, next && stepsText(next))
  submit()
}
let lastSteps = null
const mode = computed({
  get: () => (counting.value ? 'count' : 'lines'),
  set(v) {
    if (v === 'lines') lastSteps = steps.value ?? lastSteps
    setSteps(v === 'count' ? (lastSteps ?? parseSteps('count by name')) : null)
  },
})
const sortBy = (name) => {
  const now = steps.value
  if (!now) return
  const current = now.sort || (now.calls.length && stepsText({ ...now, calls: [now.calls[0]], by: [], every: '', sort: '', asc: false, limit: 0 }))
  setSteps({ ...now, sort: name, asc: current === name ? !now.asc : now.by.includes(name) })
}
/** Conditions for lines whose fields equal these values */
function conditions(list) {
  const patch = {}
  const extra = []
  for (const [field, value] of list) {
    if (value === '') continue
    if (DIMS.includes(field)) patch[field] = value
    else extra.push(equals(field, value))
  }
  return { ...patch, q: [parts.value.search, ...extra].filter(Boolean).join(' ') || null }
}
// Going to the lines is a new history step: "Back" returns the counting
const openGroup = (by) => setQuery(conditions(by.map((v, i) => [counts.answer.value.by[i], v])), 'push')
const filterBy = (field, value) => setQuery(conditions([[field, value]]), 'push')
const countBy = (field) => setQuery({ q: joinSteps(parts.value.search, `count by ${fieldText(field)}`) }, 'push')
const view = computed({ get: () => String(route.query.view ?? ''), set: (v) => setQuery({ view: v }) })

// ——— What to do with a query: save, put on a dashboard, watch, count further ———
const choice = computed(() => ({
  query: text.value,
  ...Object.fromEntries(DIMS.filter((d) => effective.value[d].size).map((d) => [d, [...effective.value[d]]])),
}))
const rule = ref(null)
const ruleOpen = ref(false)
function toRule({ query, project, ...lists }) {
  const [only] = project ?? []
  rule.value = { kind: 'count', query, op: '>', threshold: '', for: 0, ...(only && only !== '-' && { project: only }), log: { ...newLogCondition(), ...lists } }
  ruleOpen.value = true
}
const metric = ref(null)
const metricOpen = ref(false)
function toMetric(asked) {
  metric.value = asked
  metricOpen.value = true
}

const chips = computed(() => {
  const out = []
  for (const d of DIMS) {
    for (const v of filters.value[d]) out.push({ dim: d, value: v, label: `${d}: ${v}` })
  }
  return out
})
const hasFilters = computed(() => chips.value.length || parts.value.search || selection.value)
// No lines at all, and filters are not to blame: one card instead of empty panels
const bare = computed(() => ready.value && !failed.value && !lines.value.length && !hasFilters.value && !counting.value)

function resetAll() {
  draft.value = ''
  router.replace({ query: {} })
}

// ——— Selected line ———
const selected = ref(null)
watch(lines, (list) => {
  if (selected.value && ![...list, ...context.value].some((l) => l.id === selected.value.id)) selected.value = null
})
const context = ref([])
watch(selected, async (line) => {
  if (!line) return void (context.value = [])
  // A neighboring line from the same context: keep showing the previous one while the new one loads
  if (!context.value.some((l) => l.id === line.id)) context.value = []
  const found = await logs.context(line).catch(() => [line])
  if (selected.value?.id === line.id) context.value = found
})

// Link from a notification: ?org=…&line=…&at=…. The line opens with its neighbors,
// even if it is not visible in the list
useOrganizations()
  .follow(route.query.org)
  .then(async (leaving) => {
    if (leaving) return
    const { line: id, at, type, host, name, project } = route.query
    if (route.query.org) setQuery({ org: null })
    if (!id) return
    const near = await logs.context({ id, at, src: { type, host: host ?? null, name, projectId: project ?? '' } })
    const line = near.find((l) => l.id === id)
    if (line) [context.value, selected.value] = [near, line]
  })
  .catch(() => {}) // the line is gone: the logs around that time remain

function onlySource() {
  const s = selected.value.src
  setQuery({ type: s.type, host: s.host ?? null, name: s.name, project: s.host || !scope.value || s.projectId === scope.value.id ? null : s.projectId })
}

useHotkey((e) => e.key === 'Escape' && selected.value && !isTypingTarget(e), () => (selected.value = null))

// ——— Labels ———
const showFacets = ref(false)
const windowLabel = computed(() =>
  selection.value
    ? `${stamp(selection.value.from)} — ${stamp(selection.value.to)} · ${duration(Math.round((selection.value.to - selection.value.from) / 60000))}`
    : t('logs.page.wholePeriod', { period: logs.period.value }),
)
const countLabel = computed(() => t(partial.value ? 'logs.page.atLeast' : 'logs.page.lines', { n: num(total.value) }, total.value))
const shownLabel = computed(() => {
  const n = lines.value.length
  if (!n) return ''
  return n < total.value ? t('logs.page.shownLast', { n: num(n) }) : t('logs.page.shownAll')
})
// A new query starts the list from the top, and a timer refresh leaves it in place
const listKey = computed(() => JSON.stringify([route.query, scope.value?.id, logs.period.value]))
</script>

<template>
  <PageTopBar :title="t('logs.page.title')">
    <Controls class="hide-sm" />
  </PageTopBar>

  <div class="logs-page">
    <header class="logs-page__head">
      <h1>{{ t('logs.page.title') }}</h1>
      <p>{{ logs.subtitle }}</p>
    </header>

    <form class="logs-query" role="search" @submit.prevent>
      <UiSearchInput
        v-model="draft"
        class="logs-query__input"
        :placeholder="logs.placeholder"
        :aria-label="t('logs.search')"
        @keydown.enter.prevent="submit"
      />
      <UiButton variant="ghost" size="sm" class="only-compact" type="button" @click="showFacets = !showFacets">
        <SlidersHorizontal />{{ t('logs.page.filters') }}
      </UiButton>
      <UiSegmented v-model="mode" class="logs-query__mode" size="sm" :label="t('logs.count.mode')" :options="[{ value: 'lines', label: t('logs.count.lines') }, { value: 'count', label: t('logs.count.title') }]" />
      <div class="logs-query__more">
        <LogSave :choice="choice" :view="view" :disabled="!text && !chips.length" @alert="toRule" @metric="toMetric" />
        <LogSaved />
      </div>
    </form>
    <CountBuilder v-if="counting || typed.steps" :steps="steps" :fields="counts.fields.value" @change="setSteps" />

    <div v-if="hasFilters" class="logs-chips">
      <button v-if="selection" type="button" class="logs-chip is-time" @click="setWindow(null)">
        {{ windowLabel }} <X :size="12" />
      </button>
      <button v-for="c in chips" :key="c.label" type="button" class="logs-chip" @click="toggle(c.dim, c.value)">
        <span>{{ c.dim }}:</span>{{ c.value }} <X :size="12" />
      </button>
      <button v-if="parts.search" type="button" class="logs-chip" @click="setQuery({ q: joinSteps('', parts.steps) })">
        <span>{{ t('logs.page.textChip') }}</span>«{{ parts.search }}» <X :size="12" />
      </button>
      <button type="button" class="logs-chips__reset" @click="resetAll">{{ t('logs.page.resetAll') }}</button>
    </div>

    <p v-if="failed || counts.failed.value" class="logs-fail" role="alert">{{ counts.failed.value || failed }}</p>
    <p v-for="n in counting ? (counts.answer.value?.warnings ?? []) : notes" :key="n" class="logs-note"><TriangleAlert :size="14" />{{ n }}</p>

    <UiEmpty v-if="bare" :icon="ScrollText" :title="t('logs.page.noneTitle')" :text="t('logs.page.none')" />

    <section v-if="!bare" class="logs-hist">
      <header class="logs-hist__head">
        <strong class="tnum">{{ countLabel }}</strong>
        <span class="tnum">{{ windowLabel }}</span>
        <span class="logs-hist__hint">{{ t('logs.page.histHint') }}</span>
      </header>
      <LogHistogram
        :hist="hist"
        :start="start"
        :end="end"
        :from="selection?.from"
        :to="selection?.to"
        :scanned-from="partial?.from ?? null"
        @select="setWindow"
      />
    </section>

    <div v-if="!bare" class="logs-body" :class="{ 'has-details': selected && !counting, 'is-count': counting, 'show-facets': showFacets }">
      <LogFacets class="logs-body__facets" :facets="scoped ? facets.filter((f) => f.key !== 'project') : facets" @toggle="toggle" @clear="clearDim" />

      <section v-if="counting" class="logs-body__list is-count" :class="{ 'is-busy': counts.busy.value }" :aria-busy="counts.busy.value">
        <CountResult
          v-if="counts.answer.value"
          v-model:view="view"
          :answer="counts.answer.value"
          :query="text"
          :sort="steps?.sort"
          :asc="steps?.asc"
          :project-name="counts.projectName"
          @open="openGroup"
          @sort="sortBy"
        />
        <p v-else-if="counts.busy.value" class="logs-empty">{{ t('logs.count.busy') }}</p>
      </section>
      <section v-else class="logs-body__list">
        <header class="logs-list__head">
          <span class="tnum">{{ shownLabel }}</span>
          <span v-if="partial" class="logs-list__warn tnum">
            {{ t('logs.page.scanned', { n: num(partial.scanned) }, partial.scanned) }}
          </span>
          <span class="logs-list__keys">{{ t('logs.page.keys') }}</span>
        </header>
        <LogList
          v-if="lines.length"
          :lines="lines"
          :highlight="logs.highlight"
          :query-key="listKey"
          :selected-id="selected?.id"
          class="logs-list"
          @select="selected = $event"
          @end="more?.()"
        />
        <UiNothing v-else-if="ready && !failed" class="logs-nothing" :text="t('logs.page.empty')" @reset="resetAll" />
      </section>

      <LogDetails
        v-if="selected && !counting"
        class="logs-body__details"
        :line="selected"
        :context="context"
        :samples="lines"
        @close="selected = null"
        @select="selected = $event"
        @only-source="onlySource"
        @filter="filterBy"
        @count="countBy"
        @patterns="logs.reload()"
      />
    </div>
  </div>

  <RuleEditor v-if="rule" v-model:open="ruleOpen" :preset="rule" />
  <LogMetricForm v-if="metric" v-model:open="metricOpen" :choice="metric" :unit="counts.answer.value?.functions[0].unit" />
</template>

<style scoped>
.logs-fail {
  font-size: 13px;
  color: var(--status-crit);
}

.logs-note {
  display: flex;
  gap: 8px;
  align-items: baseline;
  padding: 10px 14px;
  font-size: 13px;
  background: var(--warn-bg);
  border-radius: 14px;
}

.logs-note svg {
  flex: none;
  color: var(--warn-mid);
  transform: translateY(2px);
}

.logs-page {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 48px;
}

.logs-page__head {
  margin-bottom: 18px;
}

.logs-page__head h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.logs-page__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.logs-query {
  display: flex;
  gap: 10px;
  margin-bottom: 10px;
}

.logs-query__input {
  flex: 1;
  max-width: 720px;
}


.logs-query__more {
  position: relative;
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}

.logs-query__mode {
  flex: none;
  align-self: center;
}

.logs-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-bottom: 12px;
}

.logs-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 8px 0 10px;
  border-radius: 9999px;
  font-size: 12px;
  background: var(--surface-card-mist);
  transition: background 0.15s;
}

.logs-chip span {
  color: var(--color-ash-gray);
}

.logs-chip svg {
  color: var(--color-ash-gray);
}

.logs-chip:hover {
  background: var(--active-bg);
}

.logs-chip.is-time {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

.logs-chip.is-time svg {
  color: rgb(var(--on-ink) / 0.6);
}

.logs-chips__reset {
  margin-left: 4px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.logs-chips__reset:hover {
  color: var(--color-ink-black);
}

.logs-hist {
  padding: 14px 18px 8px;
  margin-bottom: 14px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.logs-hist__head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 12px;
  margin-bottom: 14px;
  font-size: 13px;
}

.logs-hist__head strong {
  font-weight: 500;
}

.logs-hist__head span {
  color: var(--color-slate-gray);
}

.logs-hist__hint {
  margin-left: auto;
  font-size: 11.5px;
  color: var(--color-ash-gray) !important;
}

/* ——— Facets | list | details ——— */
.logs-body {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  gap: 14px;
  height: max(480px, calc(100vh - 150px));
}

.logs-body.has-details {
  grid-template-columns: 220px minmax(0, 1fr) minmax(320px, 400px);
}

.logs-body__facets {
  min-height: 0;
  overflow-y: auto;
  padding-right: 4px;
}

.logs-body__list {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.logs-body__list.is-count {
  align-self: start;
  max-height: 100%;
  overflow-y: auto;
  transition: opacity 0.15s;
}

.logs-body__list.is-busy {
  opacity: 0.6;
}

.logs-body__list.is-count :deep(.mres) {
  background: none;
}

.logs-list__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  padding: 10px 14px 8px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.logs-list__warn {
  color: var(--status-warn);
}

.logs-list__keys {
  margin-left: auto;
}

.logs-list {
  flex: 1;
  min-height: 0;
}

.logs-empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  padding: 32px 16px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.logs-nothing {
  flex: 1;
}

.logs-body__details {
  min-height: 0;
}

.only-compact {
  display: none;
}

@container (max-width: 1080px) {
  .logs-body.has-details {
    grid-template-columns: minmax(0, 1fr) minmax(300px, 380px);
  }

  .logs-body.has-details .logs-body__facets {
    display: none;
  }
}

@media (max-width: 899.98px) {
  .only-compact {
    display: inline-flex;
  }

  .logs-body,
  .logs-body.has-details {
    grid-template-columns: minmax(0, 1fr);
    height: auto;
  }

  .logs-body__facets {
    display: none;
  }

  .logs-body.show-facets .logs-body__facets {
    display: flex;
  }

  .logs-body__list {
    height: 70vh;
  }

  .logs-body__list.is-count {
    height: auto;
    max-height: none;
  }

  .logs-body__details {
    position: fixed;
    inset: auto 8px 8px;
    z-index: 60;
    max-height: 75vh;
  }

  .logs-hist__hint,
  .logs-list__keys {
    display: none;
  }
}

@media (max-width: 1023.98px) {
  .logs-page {
    padding: 24px 28px 48px;
  }
}

@media (max-width: 639.98px) {
  .logs-query {
    flex-wrap: wrap;
  }

  .logs-query__input {
    flex-basis: 100%;
  }

  .logs-page {
    padding: 18px 14px 40px;
  }
}
</style>
