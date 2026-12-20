<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { SlidersHorizontal, X } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import TelemetryControls from '@/components/widgets/TelemetryControls.vue'
import LogHistogram from '@/components/logs/LogHistogram.vue'
import LogFacets from '@/components/logs/LogFacets.vue'
import LogList from '@/components/logs/LogList.vue'
import LogDetails from '@/components/logs/LogDetails.vue'
import { PROJECTS } from '@/data/mock'
import { useTelemetry } from '@/composables/useTelemetry'
import { useHotkey, isTypingTarget } from '@/composables/useHotkey'
import {
  LEVELS,
  LEVEL_LABEL,
  LOG_SOURCES,
  TYPES,
  contextOf,
  histogram,
  logMatrix,
  scanLogs,
  totalsBySource,
} from '@/lib/logStore'
import { duration, normalize, num } from '@/lib/format'
import { t } from '@/i18n'
import { stamp } from '@/lib/time'

// Log explorer for the whole fleet. All state is in the URL (filters, text, window),
// so a link to "db-01 logs from 08:50 to 09:20, errors only" can be shared,
// and host and container charts lead here with the right window already set.
const route = useRoute()
const router = useRouter()
const tel = useTelemetry()

const DIMS = ['level', 'type', 'project', 'host', 'name']
const SRC_VALUE = {
  type: (s) => s.type,
  project: (s) => s.project?.id ?? '',
  host: (s) => s.host ?? '',
  name: (s) => s.name,
}
const LIMIT = 1000

// ——— State from the URL ———
const listOf = (v) => (v ? String(v).split(',').filter(Boolean) : [])
const filters = computed(() => Object.fromEntries(DIMS.map((d) => [d, new Set(listOf(route.query[d]))])))
const text = computed(() => String(route.query.q ?? ''))
const tokens = computed(() => normalize(text.value.trim()).split(/\s+/).filter(Boolean))

function setQuery(patch) {
  const next = { ...route.query, ...patch }
  for (const k of Object.keys(next)) if (next[k] == null || next[k] === '') delete next[k]
  router.replace({ query: next })
}

const M = computed(() => {
  void tel.state.anchor
  return logMatrix(tel)
})

// The window from the URL is valid only if it falls within the current period
const selection = computed(() => {
  const from = Number(route.query.from)
  const to = Number(route.query.to)
  if (!from || !to || to <= from) return null
  const a = Math.max(from, M.value.start)
  const b = Math.min(to, M.value.end)
  return b > a ? { from: a, to: b } : null
})
const from = computed(() => selection.value?.from ?? M.value.start)
const to = computed(() => selection.value?.to ?? M.value.end)

function setWindow(range) {
  setQuery(range ? { from: String(Math.round(range.from)), to: String(Math.round(range.to)) } : { from: null, to: null })
}

// ——— Filters ———
const levelMask = computed(() => LEVELS.map((l) => !filters.value.level.size || filters.value.level.has(l)))

function passes(src, skip) {
  for (const d of ['type', 'project', 'host', 'name']) {
    if (d === skip) continue
    const set = filters.value[d]
    if (set.size && !set.has(SRC_VALUE[d](src))) return false
  }
  return true
}
const sources = computed(() => LOG_SOURCES.filter((s) => passes(s)))

function toggle(dim, value) {
  const set = new Set(filters.value[dim])
  set.has(value) ? set.delete(value) : set.add(value)
  setQuery({ [dim]: [...set].join(',') })
}
const clearDim = (dim) => setQuery({ [dim]: null })

// ——— Data ———
const totals = computed(() => totalsBySource(M.value, from.value, to.value))
const masked = (idx) => totals.value[idx].reduce((n, v, l) => n + (levelMask.value[l] ? v : 0), 0)

const result = computed(() =>
  scanLogs(M.value, {
    sources: sources.value,
    levelMask: levelMask.value,
    text: text.value,
    from: from.value,
    to: to.value,
    limit: LIMIT,
    budget: 100000,
  }),
)
const hist = computed(() => (tokens.value.length ? result.value.hist : histogram(M.value, sources.value, levelMask.value)))
const windowTotal = computed(() =>
  tokens.value.length ? result.value.matched : sources.value.reduce((n, s) => n + masked(s.idx), 0),
)

// ——— Facets: counters that ignore the filter of their own group ———
function countBy(dim, keyOf) {
  const out = new Map()
  for (const s of LOG_SOURCES) {
    if (!passes(s, dim)) continue
    const k = keyOf(s)
    if (k === '') continue
    out.set(k, (out.get(k) ?? 0) + masked(s.idx))
  }
  return out
}

const facets = computed(() => {
  const f = filters.value
  const levelCounts = [0, 0, 0, 0]
  for (const s of sources.value) totals.value[s.idx].forEach((v, l) => (levelCounts[l] += v))

  const byCount = (a, b) => b.count - a.count || a.label.localeCompare(b.label, 'en', { numeric: true })
  const items = (dim, map, label = (v) => v) =>
    [...map.entries()]
      .map(([value, count]) => ({ value, label: label(value), count, selected: f[dim].has(value) }))
      .filter((i) => i.count || i.selected)
      .sort(byCount)

  const types = countBy('type', SRC_VALUE.type)
  const projects = countBy('project', SRC_VALUE.project)
  return [
    {
      key: 'level',
      label: t('logs.page.level'),
      items: LEVELS.map((l, k) => ({ value: l, label: LEVEL_LABEL[l], count: levelCounts[k], swatch: l, selected: f.level.has(l) })),
    },
    {
      key: 'type',
      label: t('logs.page.sourceType'),
      items: TYPES.map((tp) => ({ value: tp.key, label: tp.label, count: types.get(tp.key) ?? 0, selected: f.type.has(tp.key) })),
    },
    {
      key: 'project',
      label: t('logs.page.project'),
      items: PROJECTS.map((p) => ({ value: p.id, label: p.name, count: projects.get(p.id) ?? 0, selected: f.project.has(p.id) })),
    },
    { key: 'host', label: t('logs.page.host'), items: items('host', countBy('host', SRC_VALUE.host)) },
    {
      key: 'name',
      label: t('logs.page.name'),
      items: items('name', countBy('name', SRC_VALUE.name), (v) => (v === 'journald' ? t('logs.page.journald') : v)),
    },
  ]
})

// ——— Search: text and filters like host:db-01 level:error ———
const KEY_ALIASES = { host: 'host', level: 'level', project: 'project', type: 'type', name: 'name', container: 'name', service: 'name' }
const draft = ref(text.value)
watch(text, (v) => (draft.value = v))
let typing
watch(draft, (v) => {
  clearTimeout(typing)
  if (/\b\w+:\S/.test(v)) return // filters are applied on Enter
  typing = setTimeout(() => v !== text.value && setQuery({ q: v.trim() || null }), 300)
})

function submit() {
  clearTimeout(typing)
  const patch = {}
  const rest = draft.value.replace(/\b(\w+):(\S+)/g, (all, key, value) => {
    const dim = KEY_ALIASES[key.toLowerCase()]
    if (!dim) return all
    const set = new Set(filters.value[dim])
    value.split(',').forEach((v) => set.add(v))
    patch[dim] = [...set].join(',')
    return ''
  })
  patch.q = rest.replace(/\s+/g, ' ').trim() || null
  setQuery(patch)
}

const chips = computed(() => {
  const out = []
  for (const d of DIMS) {
    for (const v of filters.value[d]) out.push({ dim: d, value: v, label: `${d}: ${v}` })
  }
  return out
})
const hasFilters = computed(() => chips.value.length || text.value || selection.value)

function resetAll() {
  draft.value = ''
  router.replace({ query: {} })
}

// ——— Selected line ———
const selected = ref(null)
watch(result, (r) => {
  if (selected.value && !r.lines.some((l) => l.id === selected.value.id)) selected.value = null
})
const context = computed(() => (selected.value ? contextOf(M.value, selected.value) : []))

function onlySource() {
  const s = selected.value.src
  setQuery({ type: s.type, host: s.host ?? null, name: s.name, project: null })
}

useHotkey((e) => e.key === 'Escape' && selected.value && !isTypingTarget(e), () => (selected.value = null))

// ——— Labels ———
const showFacets = ref(false)
const windowLabel = computed(() =>
  selection.value
    ? `${stamp(from.value)} — ${stamp(to.value)} · ${duration(Math.round((to.value - from.value) / 60000))}`
    : t('logs.page.wholePeriod', { period: tel.PERIODS.find((p) => p.key === tel.state.period).label }),
)
const countLabel = computed(() => {
  const n = windowTotal.value
  if (tokens.value.length && !result.value.complete) return t('logs.page.atLeast', { n: num(n) }, n)
  return t('logs.page.lines', { n: num(n) }, n)
})
const shownLabel = computed(() => {
  const n = result.value.lines.length
  if (!n) return ''
  return n < windowTotal.value ? t('logs.page.shownLast', { n: num(n) }) : t('logs.page.shownAll')
})
</script>

<template>
  <PageTopBar :title="t('logs.page.title')">
    <TelemetryControls class="hide-sm" />
  </PageTopBar>

  <div class="logs-page">
    <header class="logs-page__head">
      <h1>{{ t('logs.page.title') }}</h1>
      <p>{{ t('logs.page.subtitle', { sources: t('logs.page.sources', LOG_SOURCES.length) }) }}</p>
    </header>

    <form class="logs-query" role="search" @submit.prevent>
      <UiSearchInput
        v-model="draft"
        class="logs-query__input"
        :placeholder="t('logs.page.placeholder')"
        :aria-label="t('logs.search')"
        @keydown.enter.prevent="submit"
      />
      <UiButton variant="ghost" size="sm" class="only-compact" type="button" @click="showFacets = !showFacets">
        <SlidersHorizontal />{{ t('logs.page.filters') }}
      </UiButton>
    </form>

    <div v-if="hasFilters" class="logs-chips">
      <button v-if="selection" type="button" class="logs-chip is-time" @click="setWindow(null)">
        {{ windowLabel }} <X :size="12" />
      </button>
      <button v-for="c in chips" :key="c.label" type="button" class="logs-chip" @click="toggle(c.dim, c.value)">
        <span>{{ c.dim }}:</span>{{ c.value }} <X :size="12" />
      </button>
      <button v-if="text" type="button" class="logs-chip" @click="setQuery({ q: null })">
        <span>{{ t('logs.page.textChip') }}</span>«{{ text }}» <X :size="12" />
      </button>
      <button type="button" class="logs-chips__reset" @click="resetAll">{{ t('logs.page.resetAll') }}</button>
    </div>

    <section class="logs-hist">
      <header class="logs-hist__head">
        <strong class="tnum">{{ countLabel }}</strong>
        <span class="tnum">{{ windowLabel }}</span>
        <span class="logs-hist__hint">{{ t('logs.page.histHint') }}</span>
      </header>
      <LogHistogram
        :hist="hist"
        :start="M.start"
        :end="M.end"
        :from="selection?.from"
        :to="selection?.to"
        :scanned-from="tokens.length && !result.complete ? result.oldest : null"
        @select="setWindow"
      />
    </section>

    <div class="logs-body" :class="{ 'has-details': selected, 'show-facets': showFacets }">
      <LogFacets class="logs-body__facets" :facets="facets" @toggle="toggle" @clear="clearDim" />

      <section class="logs-body__list">
        <header class="logs-list__head">
          <span class="tnum">{{ shownLabel }}</span>
          <span v-if="tokens.length && !result.complete" class="logs-list__warn tnum">
            {{ t('logs.page.scanned', { n: num(result.scanned) }, result.scanned) }}
          </span>
          <span class="logs-list__keys">{{ t('logs.page.keys') }}</span>
        </header>
        <LogList
          v-if="result.lines.length"
          :lines="result.lines"
          :tokens="tokens"
          :selected-id="selected?.id"
          class="logs-list"
          @select="selected = $event"
        />
        <div v-else class="logs-empty">
          <p>{{ t('logs.page.empty') }}</p>
          <UiButton v-if="hasFilters" variant="ghost" @click="resetAll">{{ t('logs.page.resetFilters') }}</UiButton>
        </div>
      </section>

      <LogDetails
        v-if="selected"
        class="logs-body__details"
        :line="selected"
        :context="context"
        @close="selected = null"
        @select="selected = $event"
        @only-source="onlySource"
      />
    </div>
  </div>
</template>

<style scoped>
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
  color: rgb(255 255 255 / 0.6);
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
  .logs-page {
    padding: 18px 14px 40px;
  }
}
</style>
