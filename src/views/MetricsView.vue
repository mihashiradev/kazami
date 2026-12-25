<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { BookOpen, Copy, Eye, EyeOff, Link2, Play, Plus, SlidersHorizontal, Tag, X } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiKbd from '@/components/ui/UiKbd.vue'
import TimeRangeControls from '@/components/widgets/TimeRangeControls.vue'
import PromqlEditor from '@/components/metrics/PromqlEditor.vue'
import MetricsResult from '@/components/metrics/MetricsResult.vue'
import MetricBrowser from '@/components/metrics/MetricBrowser.vue'
import QueryBuilder from '@/components/metrics/QueryBuilder.vue'
import { useMetrics } from '@backend/metrics'
import { useProjectScope } from '@/composables/useProjectScope'
import { useAuth } from '@/composables/useAuth'
import { useMetricQueries } from '@/composables/useMetricQueries'
import { usePreference } from '@/composables/usePreference'
import { REFRESH_MS, useTimeRange } from '@/composables/useTimeRange'
import { labelString, legendNames, unitFormat } from '@/lib/promql/format'
import { copyText } from '@/lib/code'
import { t } from '@/i18n'

// Metrics: PromQL queries and a chart of them. Several queries (A, B, C…)
// are drawn on one chart. Queries, labels and period are stored in the URL,
// so a link can be shared. A query runs on Enter and by itself once you stop typing.
const route = useRoute()
const router = useRouter()
const time = useTimeRange()
const metrics = useMetrics()
const { catalog, status } = metrics
time.fromQuery(route.query)

// Show only the examples that have metrics
const EXAMPLES = [
  { title: t('metrics.examples.cpuByHost'), expr: 'host_cpu_usage_percent' },
  { title: t('metrics.examples.topMemory'), expr: 'topk(5, container_memory_rss_bytes)' },
  { title: t('metrics.examples.memToLimit'), expr: 'container_memory_rss_bytes / container_memory_limit_bytes * 100 > 80' },
  { title: t('metrics.examples.restarts'), expr: 'increase(container_restarts_total[15m]) > 0' },
  { title: t('metrics.examples.logErrors'), expr: 'sum by (project) (rate(log_lines_total{level="error"}[5m]))' },
  { title: t('metrics.examples.traffic'), expr: 'sum by (project) (rate(host_network_receive_bytes_total[5m]))' },
  { title: t('metrics.examples.disksFull'), expr: 'host_disk_usage_percent > 80' },
  { title: t('metrics.examples.share5xx'), expr: 'sum by (service) (rate(http_requests_total{code=~"5.."}[5m])) / sum by (service) (rate(http_requests_total[5m])) * 100' },
  { title: t('metrics.examples.loadPerCore'), expr: 'host_load1 / host_cpu_cores' },
  { title: t('metrics.examples.hostsDown'), expr: 'host_up == 0' },
  { title: t('metrics.examples.targetsDown'), expr: 'up == 0' },
  { title: t('metrics.examples.nodeCpu'), expr: '100 - avg by (instance) (rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100' },
  { title: t('metrics.examples.nodeMemory'), expr: '(1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes) * 100' },
  { title: t('metrics.examples.nodeDisks'), expr: '(1 - node_filesystem_avail_bytes / node_filesystem_size_bytes) * 100' },
]
const NAME = /\b(?:host|container|log|http|node)_\w+|\bup\b/g
const examples = computed(() => {
  const names = new Set(catalog.value.map((m) => m.name))
  return EXAMPLES.filter((e) => e.expr.match(NAME).every((n) => names.has(n)))
})
// The catalog is refreshed with the chart, but at most once a minute: new metrics appear rarely
let loadedAt = 0
watch(
  () => time.range.value.id,
  () => {
    if (Date.now() - loadedAt < 4 * REFRESH_MS) return
    loadedAt = Date.now()
    metrics.load()
  },
  { immediate: true },
)
const nothing = computed(() => status.ready && !status.failed && !catalog.value.length)
const canConnect = computed(() => useAuth().allowed('sources'))

// ——— Queries ———
const LETTERS = 'ABCDEFGHIJ'
const fromUrl = [].concat(route.query.q ?? [])
const legendsFromUrl = [].concat(route.query.l ?? [])
const page = useMetricQueries(fromUrl.length ? fromUrl.map((q, i) => [q ?? '', legendsFromUrl[i] ?? '']) : [[metrics.initial, '']])
const { queries, results, busy } = page
const active = ref(0)
const editors = ref([])
const browserOpen = usePreference('metrics.browser', true, [true, false])
const builderOpen = usePreference('metrics.builder', false, [true, false])

// Run: commit the text as a query (on Enter / button / typing pause)
function run(i = null) {
  const changed = queries.some((q, k) => (i == null || i === k) && q.applied !== q.expr)
  for (const [k, q] of queries.entries()) if (i == null || i === k) page.apply(q)
  if (!changed) page.rerun()
}

// The page URL mirrors the queries and period
watch(
  () => ({ q: queries.map((q) => q.applied), l: queries.map((q) => q.legend), ...time.toQuery() }),
  ({ q, l, ...period }) => router.replace({ query: { ...route.query, ...period, q, l: l.some(Boolean) ? l : undefined } }),
)

function addQuery(expr = '') {
  if (queries.length >= LETTERS.length) return
  page.add(expr)
  active.value = queries.length - 1
  nextTick(() => editors.value[active.value]?.focus())
}

function removeQuery(i) {
  page.remove(i)
  if (!queries.length) page.add()
  active.value = Math.min(active.value, queries.length - 1)
}

function useExpr(expr, mode = 'replace') {
  if (mode === 'add' && queries[active.value]?.expr.trim()) return addQuery(expr)
  const q = queries[active.value] ?? queries[0]
  q.expr = expr
  page.apply(q)
  nextTick(() => editors.value[active.value]?.focus())
}

// ——— Responses ———
const evaluated = computed(() =>
  queries.map((q) => {
    const r = results.value.byId.get(q.id) ?? { empty: true }
    if (!r.series) return { q, ...r }
    let maxAbs = 0
    for (const s of r.series) for (const v of s.values) if (v != null) maxAbs = Math.max(maxAbs, Math.abs(v))
    return { q, ...r, format: unitFormat(r.unit, maxAbs) }
  }),
)
// The error refers to what is in the field now, not to the last executed query
const errorOf = (r) => r.q.draft ?? (r.error && r.expr === r.q.expr ? { message: r.error, pos: r.pos } : null)

const rows = computed(() =>
  evaluated.value.flatMap((r, k) => {
    if (!r.series || r.q.hidden) return []
    const names = legendNames(r.series, r.q.legend)
    return r.series.map((s, j) => ({
      id: `${r.q.id}:${labelString(s.labels)}`,
      letter: LETTERS[k],
      name: names[j],
      labels: s.labels,
      values: s.values,
      format: r.format,
    }))
  }),
)

const grid = computed(() => evaluated.value.find((r) => r.series && !r.q.hidden))

// ——— Odds and ends ———
const copied = ref(null)
async function copy(text, key) {
  if (await copyText(text)) {
    copied.value = key
    setTimeout(() => copied.value === key && (copied.value = null), 1400)
  }
}
const shareLink = () => copy(window.location.href, 'link')
const { project } = useProjectScope()
</script>

<template>
  <PageTopBar :title="t('metrics.title')">
    <TimeRangeControls class="hide-sm" />
  </PageTopBar>

  <div class="mpage">
    <div class="mpage__main">
      <header class="mpage__head">
        <div>
          <h1>{{ t('metrics.title') }}</h1>
          <p>{{ t('metrics.subtitle') }}</p>
          <i18n-t v-if="project" keypath="metrics.scopeHint" tag="p">
            <template #filter><code>{project="{{ project.id }}"}</code></template>
          </i18n-t>
        </div>
        <div class="mpage__head-actions">
          <UiButton size="sm" variant="ghost" @click="shareLink">
            <Link2 />{{ copied === 'link' ? t('metrics.linkCopied') : t('metrics.link') }}
          </UiButton>
          <UiButton size="sm" :variant="browserOpen ? 'ghost' : 'quiet'" @click="browserOpen = !browserOpen">
            <BookOpen />{{ t('metrics.title') }}
          </UiButton>
        </div>
      </header>

      <!-- Queries -->
      <section class="mqueries">
        <div v-for="(r, i) in evaluated" :key="r.q.id" class="mquery" :class="{ 'is-active': active === i, 'is-hidden': r.q.hidden }">
          <div class="mquery__row">
            <span class="mquery__letter">{{ LETTERS[i] }}</span>
            <PromqlEditor
              :ref="(el) => (editors[i] = el)"
              v-model="r.q.expr"
              :error-pos="errorOf(r)?.pos ?? null"
              @run="run(i)"
              @focusin="active = i"
            />
            <div class="mquery__tools">
              <button type="button" :class="{ 'is-on': builderOpen }" :aria-pressed="builderOpen" :title="t('metrics.build.toggle')" :aria-label="t('metrics.build.toggle')" @click="builderOpen = !builderOpen">
                <SlidersHorizontal :size="15" />
              </button>
              <button type="button" :class="{ 'is-on': r.q.showLegend }" :title="t('metrics.query.legend')" :aria-label="t('metrics.query.legend')" @click="r.q.showLegend = !r.q.showLegend">
                <Tag :size="15" />
              </button>
              <button type="button" :title="r.q.hidden ? t('metrics.query.showOnChart') : t('metrics.query.hideFromChart')" :aria-label="r.q.hidden ? t('metrics.query.show') : t('metrics.query.hide')" @click="r.q.hidden = !r.q.hidden">
                <EyeOff v-if="r.q.hidden" :size="15" />
                <Eye v-else :size="15" />
              </button>
              <button type="button" :title="t('metrics.query.copy')" :aria-label="t('metrics.query.copy')" @click="copy(r.q.expr, r.q.id)">
                <Copy :size="15" />
              </button>
              <button type="button" :title="t('metrics.query.remove')" :aria-label="t('metrics.query.remove')" @click="removeQuery(i)">
                <X :size="15" />
              </button>
            </div>
          </div>

          <QueryBuilder v-if="builderOpen" v-model="r.q.expr" @run="run(i)" @focusin="active = i" />

          <div v-if="r.q.showLegend" class="mquery__legend">
            <label>
              {{ t('metrics.query.legendLabel') }}
              <input v-model="r.q.legend" placeholder="{{host}} · {{container}}" spellcheck="false" />
            </label>
          </div>

          <p v-if="errorOf(r)" class="mquery__msg is-error" role="alert">{{ errorOf(r).message }}</p>
          <p v-else-if="r.series && !r.series.length" class="mquery__msg">{{ r.warnings[0] ?? t('metrics.query.noData') }}</p>
          <p v-else-if="r.series" class="mquery__msg">
            {{ t('metrics.seriesCount', r.series.length) }}
            <span v-if="copied === r.q.id"> · {{ t('metrics.query.copied') }}</span>
            <span v-for="w in r.warnings" :key="w" class="is-warn"> · {{ w }}</span>
          </p>
        </div>

        <div class="mqueries__actions">
          <UiButton size="sm" variant="ghost" :disabled="queries.length >= LETTERS.length" @click="addQuery()"><Plus />{{ t('metrics.query.add') }}</UiButton>
          <UiButton size="sm" variant="primary" :aria-busy="busy" @click="run()"><Play />{{ t('metrics.query.run') }}</UiButton>
          <span class="mqueries__hint">{{ t('metrics.hint.keys') }} <UiKbd>Ctrl</UiKbd> <UiKbd>Space</UiKbd> {{ t('metrics.hint.suggest') }}</span>
        </div>
      </section>

      <!-- Examples -->
      <div v-if="examples.length" class="mexamples">
        <span>{{ t('metrics.examplesLabel') }}</span>
        <button v-for="e in examples" :key="e.title" type="button" :title="e.expr" @click="useExpr(e.expr)">{{ e.title }}</button>
      </div>

      <MetricsResult v-if="rows.length" :rows="rows" :times="grid.times" :step-ms="grid.stepMs" :class="{ 'is-busy': busy }" />
      <div v-else class="mempty">
        <p v-if="nothing">
          {{ t('metrics.nothing') }}
          <RouterLink v-if="canConnect" to="/settings/sources">{{ t('metrics.connect') }}</RouterLink>
        </p>
        <p v-else>{{ t('metrics.empty') }}</p>
      </div>
    </div>

    <MetricBrowser v-if="browserOpen" class="mpage__browser" @use="useExpr" />
  </div>
</template>

<style scoped>
.mpage {
  container-type: inline-size;
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 18px;
  padding: 32px clamp(28px, 3vw, 56px) 64px;
}

.mpage__browser {
  flex: 0 0 300px;
}

.mpage__main {
  flex: 1 1 0;
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}

.mpage__head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 6px;
}

.mpage__head h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.mpage__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.mpage__head-actions {
  display: flex;
  gap: 6px;
}

.mpage__browser {
  position: sticky;
  top: 72px;
  align-self: start;
  max-height: calc(100vh - 96px);
}

/* ——— Queries ——— */
.mqueries {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.mquery {
  padding: 10px 10px 8px;
  border-radius: 14px;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: box-shadow 0.15s;
}

.mquery.is-active {
  box-shadow: inset 0 0 0 1px var(--line-strong);
}

.mquery.is-hidden {
  opacity: 0.55;
}

.mquery__row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.mquery__letter {
  flex: none;
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  margin-top: 8px;
  border-radius: 7px;
  font-size: 12px;
  font-weight: 500;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

.mquery__tools {
  display: flex;
  gap: 2px;
  margin-top: 5px;
}

.mquery__tools button {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  color: var(--color-ash-gray);
  transition: background 0.15s, color 0.15s;
}

.mquery__tools button:hover,
.mquery__tools button.is-on {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.mquery__legend {
  margin: 6px 0 0 32px;
}

.mquery__legend label {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.mquery__legend input {
  flex: 1;
  max-width: 360px;
  height: 30px;
  padding: 0 10px;
  border: 0;
  border-radius: 8px;
  outline: none;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
  background: var(--surface-card-mist);
}

.mquery__msg {
  margin: 6px 0 0 32px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.mquery__msg.is-error {
  color: var(--status-crit);
}

.mquery__msg .is-warn {
  color: var(--status-warn);
}

.mqueries__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.mqueries__hint {
  margin-left: auto;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

/* ——— Examples ——— */
.mexamples {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
}

.mexamples span {
  margin-right: 2px;
  color: var(--color-ash-gray);
}

.mexamples button {
  height: 26px;
  padding: 0 10px;
  border-radius: 9999px;
  font-size: 12px;
  color: var(--color-ink-soft);
  background: var(--surface-card-mist);
  transition: background 0.15s;
}

.mexamples button:hover {
  background: var(--active-bg);
}

.is-busy {
  opacity: 0.7;
  transition: opacity 0.2s 0.4s;
}

.mempty a {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.mempty {
  display: grid;
  place-items: center;
  min-height: 240px;
  border-radius: var(--radius-card);
  font-size: 13px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

/* The container is the page itself, so only rules for nested blocks make it narrow */
@container (max-width: 980px) {
  .mpage__main {
    flex-basis: 100%;
  }

  .mpage__browser {
    position: static;
    flex-basis: 100%;
    max-height: 420px;
    order: -1;
  }

  .mqueries__hint {
    display: none;
  }
}

@media (max-width: 1023.98px) {
  .mpage {
    padding: 24px 28px 48px;
  }
}

@media (max-width: 639.98px) {
  .mpage {
    padding: 18px 14px 40px;
  }

  .mquery__tools button:nth-child(2),
  .mquery__tools button:nth-child(4) {
    display: none;
  }
}
</style>
