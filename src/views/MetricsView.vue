<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { BookOpen, Copy, Eye, EyeOff, Link2, Play, Plus, Tag, X } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiKbd from '@/components/ui/UiKbd.vue'
import TelemetryControls from '@/components/widgets/TelemetryControls.vue'
import PromqlEditor from '@/components/metrics/PromqlEditor.vue'
import MetricsResult from '@/components/metrics/MetricsResult.vue'
import MetricBrowser from '@/components/metrics/MetricBrowser.vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { usePreference } from '@/composables/usePreference'
import { metricStore } from '@/data/metricsMock'
import { PromqlError, parse } from '@/lib/promql/parse'
import { evaluate } from '@/lib/promql/evaluate'
import { labelString, legendNames, unitFormat, unitOf } from '@/lib/promql/format'
import { copyText } from '@/lib/code'
import { t } from '@/i18n'

// Metrics: PromQL queries and a chart of them. Several queries (A, B, C…)
// are drawn on one chart. Queries and labels are stored in the URL, so a link
// can be shared. A query runs on Enter and by itself once you stop typing.
const route = useRoute()
const router = useRouter()
const tel = useTelemetry()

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
]

// ——— Queries ———
const LETTERS = 'ABCDEFGHIJ'
let seq = 0
const makeQuery = (expr = '', legend = '') => reactive({ id: ++seq, expr, legend, applied: expr, hidden: false, showLegend: !!legend })

const fromUrl = [].concat(route.query.q ?? [])
const legendsFromUrl = [].concat(route.query.l ?? [])
const queries = reactive(
  fromUrl.length ? fromUrl.map((q, i) => makeQuery(q, legendsFromUrl[i] ?? '')) : [makeQuery(EXAMPLES[0].expr)],
)
const active = ref(0)
const editors = ref([])
const browserOpen = usePreference('metrics.browser', true, [true, false])

// Run: commit the text as a query (on Enter / button / typing pause)
function run(i = null) {
  for (const [k, q] of queries.entries()) if (i == null || i === k) q.applied = q.expr
}

const timers = new Map()
watch(
  () => queries.map((q) => q.expr),
  (exprs) =>
    exprs.forEach((e, k) => {
      const q = queries[k]
      clearTimeout(timers.get(q.id))
      timers.set(
        q.id,
        setTimeout(() => {
          // By itself we run only what already parses without errors
          try {
            parse(q.expr)
            q.applied = q.expr
          } catch {
            /* wait until typing is done */
          }
        }, 700),
      )
    }),
)

// The page URL mirrors the queries
watch(
  () => queries.map((q) => [q.applied, q.legend]),
  (pairs) => {
    const q = pairs.map((p) => p[0])
    const l = pairs.map((p) => p[1])
    router.replace({ query: { ...route.query, q, l: l.some(Boolean) ? l : undefined } })
  },
  { deep: true },
)

function addQuery(expr = '') {
  if (queries.length >= LETTERS.length) return
  queries.push(makeQuery(expr))
  active.value = queries.length - 1
  nextTick(() => editors.value[active.value]?.focus())
}

function removeQuery(i) {
  queries.splice(i, 1)
  if (!queries.length) queries.push(makeQuery())
  active.value = Math.min(active.value, queries.length - 1)
}

function useExpr(expr, mode = 'replace') {
  if (mode === 'add' && queries[active.value]?.expr.trim()) return addQuery(expr)
  const q = queries[active.value] ?? queries[0]
  q.expr = expr
  q.applied = expr
  nextTick(() => editors.value[active.value]?.focus())
}

// ——— Evaluation ———
const evaluated = computed(() => {
  void tel.state.anchor
  const store = metricStore(tel)
  return queries.map((q) => {
    if (!q.applied.trim()) return { q, empty: true }
    try {
      const ast = parse(q.applied)
      const res = evaluate(ast, store)
      const series = res.kind === 'scalar' ? [{ labels: {}, values: res.values }] : res.series
      const maxAbs = Math.max(0, ...series.flatMap((s) => s.values.filter((v) => v != null).map(Math.abs)))
      return { q, series, warnings: res.warnings, format: unitFormat(unitOf(ast), maxAbs) }
    } catch (e) {
      if (e instanceof PromqlError) return { q, error: e.message, pos: e.pos }
      return { q, error: t('metrics.runFailed', { msg: e.message }) }
    }
  })
})

// The error is shown for what is in the field now, not for the last executed query
const draftError = (q) => {
  if (!q.expr.trim() || q.expr === q.applied) return null
  try {
    parse(q.expr)
    return null
  } catch (e) {
    return e instanceof PromqlError ? { message: e.message, pos: e.pos } : null
  }
}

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

const store = computed(() => {
  void tel.state.anchor
  return metricStore(tel)
})

// ——— Odds and ends ———
const copied = ref(null)
async function copy(text, key) {
  if (await copyText(text)) {
    copied.value = key
    setTimeout(() => copied.value === key && (copied.value = null), 1400)
  }
}
const shareLink = () => copy(window.location.href, 'link')
</script>

<template>
  <PageTopBar :title="t('metrics.title')">
    <TelemetryControls class="hide-sm" />
  </PageTopBar>

  <div class="mpage" :class="{ 'has-browser': browserOpen }">
    <div class="mpage__main">
      <header class="mpage__head">
        <div>
          <h1>{{ t('metrics.title') }}</h1>
          <p>{{ t('metrics.subtitle') }}</p>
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
              :error-pos="(draftError(r.q) ?? (r.q.expr === r.q.applied ? r : null))?.pos ?? null"
              @run="run(i)"
              @focusin="active = i"
            />
            <div class="mquery__tools">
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

          <div v-if="r.q.showLegend" class="mquery__legend">
            <label>
              {{ t('metrics.query.legendLabel') }}
              <input v-model="r.q.legend" placeholder="{{host}} · {{container}}" spellcheck="false" />
            </label>
          </div>

          <p v-if="draftError(r.q)" class="mquery__msg is-error">{{ draftError(r.q).message }}</p>
          <p v-else-if="r.error && r.q.expr === r.q.applied" class="mquery__msg is-error">{{ r.error }}</p>
          <p v-else-if="r.series && !r.series.length" class="mquery__msg">{{ t('metrics.query.noData') }}</p>
          <p v-else-if="r.series" class="mquery__msg">
            {{ t('metrics.seriesCount', r.series.length) }}
            <span v-if="copied === r.q.id"> · {{ t('metrics.query.copied') }}</span>
            <span v-for="w in r.warnings" :key="w" class="is-warn"> · {{ w }}</span>
          </p>
        </div>

        <div class="mqueries__actions">
          <UiButton size="sm" variant="ghost" :disabled="queries.length >= LETTERS.length" @click="addQuery()"><Plus />{{ t('metrics.query.add') }}</UiButton>
          <UiButton size="sm" variant="primary" @click="run()"><Play />{{ t('metrics.query.run') }}</UiButton>
          <span class="mqueries__hint">{{ t('metrics.hint.keys') }} <UiKbd>Ctrl</UiKbd> <UiKbd>Space</UiKbd> {{ t('metrics.hint.suggest') }}</span>
        </div>
      </section>

      <!-- Examples -->
      <div class="mexamples">
        <span>{{ t('metrics.examplesLabel') }}</span>
        <button v-for="e in EXAMPLES" :key="e.title" type="button" :title="e.expr" @click="useExpr(e.expr)">{{ e.title }}</button>
      </div>

      <MetricsResult v-if="rows.length" :rows="rows" :times="store.times" :step-ms="store.stepMs" />
      <div v-else class="mempty">
        <p>{{ t('metrics.empty') }}</p>
      </div>
    </div>

    <MetricBrowser v-if="browserOpen" class="mpage__browser" @use="useExpr" />
  </div>
</template>

<style scoped>
.mpage {
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 18px;
  padding: 32px clamp(28px, 3vw, 56px) 64px;
}

.mpage.has-browser {
  grid-template-columns: minmax(0, 1fr) 300px;
}

.mpage__main {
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
  box-shadow: inset 0 0 0 1px #d9d9de;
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

.mempty {
  display: grid;
  place-items: center;
  min-height: 240px;
  border-radius: var(--radius-card);
  font-size: 13px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

@container (max-width: 980px) {
  .mpage.has-browser {
    grid-template-columns: minmax(0, 1fr);
  }

  .mpage__browser {
    position: static;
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

  .mquery__tools button:nth-child(1),
  .mquery__tools button:nth-child(3) {
    display: none;
  }
}
</style>
