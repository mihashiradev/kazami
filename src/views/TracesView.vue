<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { SlidersHorizontal, TriangleAlert, Waypoints, Workflow, X } from 'lucide-vue-next'
import { Controls } from '@backend/controls'
import { useSources } from '@backend/sources'
import { tracesOn, useTraces } from '@backend/traces'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import LogFacets from '@/components/logs/LogFacets.vue'
import TraceHeat from '@/components/traces/TraceHeat.vue'
import TraceList from '@/components/traces/TraceList.vue'
import TraceOperations from '@/components/traces/TraceOperations.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { useOrganizations } from '@/composables/useOrganizations'
import { useProjectScope } from '@/composables/useProjectScope'
import { duration, num } from '@/lib/format'
import { stamp } from '@/lib/time'
import { TRACE_ID, serviceColors, spanText } from '@/lib/traces'
import { t } from '@/i18n'

// Traces: which requests ran, how long they took and where the errors are. All state is in the URL, as in "Logs",
// so the service page, charts and Kazami AI lead here with filters already set
const route = useRoute()
const router = useRouter()
useOrganizations().follow(route.query.org)

const listOf = (v) => new Set(v ? String(v).split(',').filter(Boolean) : [])
const { project: scope } = useProjectScope()
const filters = computed(() => ({
  service: listOf(route.query.service), project: listOf(route.query.project), name: String(route.query.name ?? ''), status: ['ok', 'error'].includes(route.query.status) ? route.query.status : '',
  query: String(route.query.q ?? ''), min: Number(route.query.min) || 0, max: Number(route.query.max) || 0, all: route.query.all === '1', order: route.query.sort === 'slow' ? 'slow' : 'new',
}))
const scoped = computed(() => !!scope.value && !filters.value.project.size)
const choice = computed(() => (scoped.value ? { ...filters.value, project: new Set([scope.value.id]) } : filters.value))
const asked = computed(() => ({ from: Number(route.query.from) || 0, to: Number(route.query.to) || 0 }))

function setQuery(patch) {
  const next = { ...route.query, ...patch, org: null }
  for (const k of Object.keys(next)) if (next[k] == null || next[k] === '') delete next[k]
  return router.replace({ query: next })
}

const traces = useTraces({ choice: () => choice.value, asked: () => asked.value })
const { selection, start, end, ready, failed, notes, heat, operations, items, more } = traces
watch(asked, traces.reach, { immediate: true })

// ——— Search ———
const draft = ref(filters.value.query)
watch(() => filters.value.query, (v) => (draft.value = v))
let typing
watch(draft, (v) => {
  clearTimeout(typing)
  if (TRACE_ID.test(v.trim())) return // a trace ID is opened on Enter
  typing = setTimeout(() => v !== filters.value.query && setQuery({ q: v.trim() }), 400)
})
function submit() {
  clearTimeout(typing)
  const text = draft.value.trim()
  if (TRACE_ID.test(text)) return router.push(`/traces/${text.toLowerCase()}`)
  setQuery({ q: text })
}

// ——— Lists on the left ———
// The hub counts operations ignoring these filters, so one can see how many requests a choice will add
const fits = (o, skip) => {
  const f = choice.value
  return (skip === 'service' || !f.service.size || f.service.has(o.service)) && (skip === 'name' || !f.name || f.name === o.name) && (skip === 'project' || !f.project.size || f.project.has(o.project ?? '-'))
}
const countOf = (o) => (choice.value.status === 'error' ? o.errors : choice.value.status === 'ok' ? o.count - o.errors : o.count)
const facets = computed(() => {
  const group = (dim, value, label = (v) => v) => {
    const n = new Map()
    for (const o of operations.value) if (fits(o, dim)) n.set(value(o), (n.get(value(o)) ?? 0) + countOf(o))
    const chosen = dim === 'name' ? new Set(filters.value.name ? [filters.value.name] : []) : filters.value[dim]
    for (const v of chosen) if (!n.has(v)) n.set(v, 0)
    return [...n].map(([v, count]) => ({ value: v, label: label(v), count, selected: chosen.has(v) })).filter((x) => x.count || x.selected).sort((a, b) => b.count - a.count)
  }
  const near = operations.value.filter((o) => fits(o))
  const bad = near.reduce((n, o) => n + o.errors, 0)
  const whole = near.reduce((n, o) => n + o.count, 0)
  const project = group('project', (o) => o.project ?? '-', (v) => traces.projects.value.find((p) => p.value === v)?.label ?? v)
  return [
    { key: 'status', label: t('traces.facet.status'), items: [{ value: 'error', label: t('traces.facet.error'), count: bad, swatch: 'error', selected: filters.value.status === 'error' }, { value: 'ok', label: t('traces.facet.ok'), count: whole - bad, swatch: 'info', selected: filters.value.status === 'ok' }] },
    { key: 'service', label: t('traces.facet.service'), items: group('service', (o) => o.service) },
    { key: 'name', label: t('traces.facet.name'), items: group('name', (o) => o.name) },
    // Only one project: nothing to choose from
    ...(scoped.value || (project.length < 2 && !filters.value.project.size) ? [] : [{ key: 'project', label: t('traces.facet.project'), items: project }]),
  ]
})
function toggle(dim, value) {
  if (dim === 'status' || dim === 'name') return setQuery({ [dim]: filters.value[dim] === value ? '' : value })
  const set = new Set(filters.value[dim])
  set.has(value) ? set.delete(value) : set.add(value)
  setQuery({ [dim]: [...set].join(',') })
}

// ——— What is selected ———
const setWindow = (s) => setQuery(s ? { from: String(Math.round(s.from)), to: String(Math.round(s.to)), min: s.min ? String(+s.min.toFixed(4)) : '', max: s.max ? String(+s.max.toFixed(4)) : '' } : { from: '', to: '', min: '', max: '' })
const windowLabel = computed(() =>
  selection.value
    ? `${stamp(selection.value.from)} — ${stamp(selection.value.to)} · ${duration(Math.max(1, Math.round((selection.value.to - selection.value.from) / 60_000)))}`
    : t('logs.page.wholePeriod', { period: traces.period.value }),
)
const lengthLabel = computed(() => {
  const { min, max } = filters.value
  const ms = (v) => spanText(v * 1e6)
  return min && max ? `${ms(min)} — ${ms(max)}` : min ? t('traces.page.longer', { n: ms(min) }) : max ? t('traces.page.shorter', { n: ms(max) }) : ''
})
const chips = computed(() => {
  const f = filters.value
  return [
    ...[...f.service].map((v) => ({ key: `s${v}`, name: t('traces.facet.service'), value: v, drop: () => toggle('service', v) })),
    ...(f.name ? [{ key: 'n', name: t('traces.facet.name'), value: f.name, drop: () => setQuery({ name: '' }) }] : []),
    ...(f.status ? [{ key: 'e', name: t('traces.facet.status'), value: t(`traces.facet.${f.status}`), drop: () => setQuery({ status: '' }) }] : []),
    ...[...f.project].map((v) => ({ key: `p${v}`, name: t('traces.facet.project'), value: traces.projects.value.find((p) => p.value === v)?.label ?? v, drop: () => toggle('project', v) })),
    ...(lengthLabel.value ? [{ key: 'd', name: t('traces.page.length'), value: lengthLabel.value, drop: () => setQuery({ min: '', max: '' }) }] : []),
    ...(f.query ? [{ key: 'q', name: t('traces.page.query'), value: f.query, drop: () => setQuery({ q: '' }) }] : []),
  ]
})
const hasFilters = computed(() => chips.value.length || selection.value)
function resetAll() {
  draft.value = ''
  router.replace({ query: Object.fromEntries(Object.entries(route.query).filter(([k]) => ['sort', 'all', 'view'].includes(k))) })
}

// No traces at all, and filters are not to blame: one card instead of empty panels
const bare = computed(() => ready.value && !failed.value && !items.value.length && !hasFilters.value && !heat.value?.spans)
const { canAdd } = useSources()

const view = computed({ get: () => (route.query.view === 'ops' ? 'ops' : 'list'), set: (v) => setQuery({ view: v === 'ops' ? v : '' }) })
const order = computed({ get: () => filters.value.order, set: (v) => setQuery({ sort: v === 'slow' ? v : '' }) })
const depth = computed({ get: () => (filters.value.all ? 'all' : 'entry'), set: (v) => setQuery({ all: v === 'all' ? '1' : '' }) })
const chosenOps = computed(() => operations.value.filter((o) => fits(o) && countOf(o)))
const pickOperation = (o) => setQuery({ service: o.service, name: o.name, view: '' })

const colors = computed(() => serviceColors([...operations.value.map((o) => o.service), ...items.value.flatMap((x) => x.services.map((s) => s.service))]))
const showFacets = ref(false)
const badShare = computed(() => ((heat.value?.errors ?? 0) / Math.max(1, heat.value?.spans ?? 0)) * 100)
</script>

<template>
  <PageTopBar :title="t('traces.page.title')">
    <Controls class="hide-sm" />
  </PageTopBar>

  <div class="exp-page">
    <header class="exp-page__head">
      <h1>{{ t('traces.page.title') }}</h1>
      <p>{{ t('traces.page.subtitle') }}</p>
    </header>

    <UiEmpty v-if="!tracesOn" :icon="Workflow" :title="t('traces.off.title')" :text="t('traces.off.text')">
      <UiButton as="RouterLink" to="/settings/data" variant="ghost">{{ t('traces.off.settings') }}</UiButton>
    </UiEmpty>
    <template v-else>
      <form class="exp-query" role="search" @submit.prevent>
        <UiSearchInput v-model="draft" class="exp-query__input" :placeholder="t('traces.page.placeholder')" :aria-label="t('traces.page.search')" @keydown.enter.prevent="submit" />
        <UiButton variant="ghost" size="sm" class="only-compact" type="button" @click="showFacets = !showFacets"><SlidersHorizontal />{{ t('logs.page.filters') }}</UiButton>
        <UiSegmented v-model="depth" class="exp-query__mode" size="sm" :label="t('traces.page.where')" :options="[{ value: 'entry', label: t('traces.page.entry') }, { value: 'all', label: t('traces.page.allSpans') }]" />
      </form>

      <div v-if="hasFilters" class="exp-chips">
        <button v-if="selection" type="button" class="exp-chip is-time" @click="setQuery({ from: '', to: '' })">{{ windowLabel }} <X :size="12" /></button>
        <button v-for="c in chips" :key="c.key" type="button" class="exp-chip" @click="c.drop"><span>{{ c.name }}:</span>{{ c.value }} <X :size="12" /></button>
        <button type="button" class="exp-chips__reset" @click="resetAll">{{ t('logs.page.resetAll') }}</button>
      </div>

      <p v-if="failed" class="exp-fail" role="alert">{{ failed }}</p>
      <p v-for="n in notes" :key="n" class="exp-note"><TriangleAlert :size="14" />{{ n }}</p>

      <UiEmpty v-if="bare" :icon="Workflow" :title="t('traces.none.title')" :text="t('traces.none.text')">
        <UiButton v-if="canAdd" as="RouterLink" to="/settings/sources" variant="primary"><Waypoints />{{ t('traces.none.sources') }}</UiButton>
        <UiButton as="RouterLink" to="/help/data" variant="ghost">{{ t('traces.none.help') }}</UiButton>
      </UiEmpty>

      <template v-else>
        <section class="exp-hist">
          <header class="exp-hist__head">
            <strong class="tnum">{{ t(filters.all ? 'traces.page.spans' : 'traces.page.requests', { n: num(heat?.spans ?? 0) }, heat?.spans ?? 0) }}</strong>
            <span v-if="heat?.errors" class="tv-bad tnum">{{ t('traces.page.failed', { n: num(heat.errors), p: num(badShare, badShare < 10 ? 1 : 0) }) }}</span>
            <span class="tnum">{{ windowLabel }}</span>
            <span class="exp-hist__hint">{{ t('traces.heat.hint') }}</span>
          </header>
          <TraceHeat :heat="heat" :start="start" :end="end" :from="selection?.from" :to="selection?.to" :min="filters.min" :max="filters.max" @select="setWindow" />
        </section>

        <div class="exp-body tv-body" :class="{ 'show-facets': showFacets }">
          <LogFacets class="exp-body__facets" :facets="facets" @toggle="toggle" @clear="setQuery({ [$event]: '' })" />
          <section class="exp-body__list">
            <header class="exp-list__head tv-head">
              <UiSegmented v-model="view" size="sm" :label="t('traces.page.view')" :options="[{ value: 'list', label: t('traces.page.title') }, { value: 'ops', label: t('traces.ops.title') }]" />
              <UiSegmented v-if="view === 'list'" v-model="order" class="tv-order" size="sm" :label="t('traces.page.order')" :options="[{ value: 'new', label: t('traces.page.new') }, { value: 'slow', label: t('traces.page.slow') }]" />
            </header>
            <TraceOperations v-if="view === 'ops' && chosenOps.length" :items="chosenOps" :colors="colors" @pick="pickOperation" />
            <template v-else-if="view === 'list' && items.length">
              <TraceList :items="items" :colors="colors" />
              <UiButton v-if="more" variant="quiet" size="sm" class="tv-more" @click="more">{{ t('traces.list.more') }}</UiButton>
              <p v-else-if="filters.order === 'slow' && items.length >= 50" class="tv-end">{{ t('traces.list.slowest', { n: items.length }) }}</p>
            </template>
            <UiNothing v-else-if="ready && !failed" class="exp-nothing" :text="t('traces.page.empty')" @reset="resetAll" />
          </section>
        </div>
      </template>
    </template>
  </div>
</template>

<style scoped src="./explorer.css"></style>
<style scoped>
/* A list shorter than the screen is not stretched, a long one scrolls with the page */
.tv-body {
  align-items: start;
  height: auto;
}

.tv-body .exp-body__list {
  min-height: 220px;
  overflow: visible;
}

.tv-head {
  padding: 10px 10px 8px;
}

.tv-order {
  margin-left: auto;
}

.tv-bad {
  color: var(--crit-text) !important;
}

.tv-more {
  align-self: center;
  margin: 2px 0 12px;
}

.tv-end {
  padding: 2px 16px 14px;
  font-size: 12px;
  text-align: center;
  color: var(--color-ash-gray);
}

@media (min-width: 900px) {
  .tv-body .exp-body__facets {
    position: sticky;
    top: 68px;
    max-height: calc(100vh - 84px);
  }
}

@media (max-width: 899.98px) {
  .tv-body .exp-body__list {
    height: auto;
  }
}
</style>
