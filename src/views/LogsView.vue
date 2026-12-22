<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { SlidersHorizontal, TriangleAlert, X } from 'lucide-vue-next'
import { Controls } from '@backend/controls'
import { useLogs } from '@backend/logs'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import LogHistogram from '@/components/logs/LogHistogram.vue'
import LogFacets from '@/components/logs/LogFacets.vue'
import LogList from '@/components/logs/LogList.vue'
import LogDetails from '@/components/logs/LogDetails.vue'
import { useOrganizations } from '@/composables/useOrganizations'
import { useHotkey, isTypingTarget } from '@/composables/useHotkey'
import { duration, num } from '@/lib/format'
import { t } from '@/i18n'
import { stamp } from '@/lib/time'

// Log explorer for the whole fleet. All state is in the URL (filters, text, window),
// so a link to "db-01 logs from 08:50 to 09:20, errors only" can be shared,
// and host and container charts lead here with the right window already set.
const route = useRoute()
const router = useRouter()

const DIMS = ['level', 'type', 'project', 'host', 'name']
// ——— State from the URL ———
const listOf = (v) => (v ? String(v).split(',').filter(Boolean) : [])
const filters = computed(() => Object.fromEntries(DIMS.map((d) => [d, new Set(listOf(route.query[d]))])))
const text = computed(() => String(route.query.q ?? ''))

function setQuery(patch) {
  const next = { ...route.query, ...patch }
  for (const k of Object.keys(next)) if (next[k] == null || next[k] === '') delete next[k]
  router.replace({ query: next })
}

const asked = computed(() => ({ from: Number(route.query.from) || 0, to: Number(route.query.to) || 0 }))
const logs = useLogs({ filters: () => filters.value, text: () => text.value, asked: () => asked.value })
// selection is the chosen window; only the part of it from the URL that falls within the current period applies
const { selection, start, end, ready, failed, notes, hist, facets, lines, total, partial, more } = logs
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
  if (FILTER.test(v)) return // filters are applied on Enter
  typing = setTimeout(() => v !== text.value && setQuery({ q: v.trim() || null }), 300)
})

function submit() {
  clearTimeout(typing)
  const patch = {}
  const rest = draft.value.replace(new RegExp(FILTER, 'gi'), (all, space, key, value) => {
    const dim = KEY_ALIASES[key.toLowerCase()]
    const set = new Set(patch[dim] ?? filters.value[dim])
    for (const v of value.match(/"[^"]*"|[^,"]+/g) ?? []) if (v !== '""') set.add(v.replaceAll('"', ''))
    patch[dim] = set
    return space
  })
  for (const dim of Object.keys(patch)) patch[dim] = [...patch[dim]].join(',')
  patch.q = rest.trim() || null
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
  setQuery({ type: s.type, host: s.host ?? null, name: s.name, project: null })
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
const listKey = computed(() => JSON.stringify([route.query, logs.period.value]))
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

    <p v-if="failed" class="logs-fail" role="alert">{{ failed }}</p>
    <p v-for="n in notes" :key="n" class="logs-note"><TriangleAlert :size="14" />{{ n }}</p>

    <section class="logs-hist">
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

    <div class="logs-body" :class="{ 'has-details': selected, 'show-facets': showFacets }">
      <LogFacets class="logs-body__facets" :facets="facets" @toggle="toggle" @clear="clearDim" />

      <section class="logs-body__list">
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
        <div v-else-if="ready && !failed" class="logs-empty">
          <p>{{ t(hasFilters ? 'logs.page.empty' : 'logs.page.none') }}</p>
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
