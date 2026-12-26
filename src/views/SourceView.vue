<script setup>
import { computed, inject, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { AlertTriangle, Ban, FileText, Link2, LoaderCircle, Pause, Pencil, Play, Plus, Trash2, Workflow } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiTag from '@/components/ui/UiTag.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import KindBadge from '@/components/sources/KindBadge.vue'
import ServiceCards from '@/components/services/ServiceCards.vue'
import ScrapeModal from '@/components/sources/ScrapeModal.vue'
import BindSourceModal from '@/components/sources/BindSourceModal.vue'
import { useAction } from '@/composables/useAction'
import { useFamilies, useSourceServices, useSources } from '@backend/sources'
import { tracesOn } from '@backend/traces'
import { num } from '@/lib/format'
import { HEAVY_SERIES, KINDS, METRIC_TYPES, RULE_TYPES, SOURCE_STATUS, effectiveSeries, lastSeen, rate, richText, ruleMatches, scrapeError, seriesCount, seriesText } from '@/lib/sources'
import { groupText, shortGroup } from '@/lib/exporters'
import { localeTag, t } from '@/i18n'
import { seeded } from '@/lib/random'

// Source card: what it sends and how much, attributes, series filters
// and how it is connected. Lives inside settings: the header and sections are theirs.
const props = defineProps({ id: { type: String, required: true } })
const route = useRoute()
const router = useRouter()
const src = useSources({ rates: true })
const fam = useFamilies(() => props.id)
const services = useSourceServices(() => props.id)
const { busy, error, run } = useAction()
let seq = 0
const uid = (p) => `${p}${Date.now().toString(36)}${(++seq).toString(36)}`

// Source metrics arrive separately: the hub counts them from active series
const s = computed(() => {
  const found = src.byId(props.id)
  if (!found) return null
  const families = fam.items.value
  const raw = families.reduce((a, f) => a + f.series, 0)
  return { ...found, families, rawSeries: Math.max(found.rawSeries, raw), series: found.series || raw }
})
const may = computed(() => !!s.value && src.canEdit(s.value))
// A source the hub discovered itself will reappear after deletion: one can only stop accepting its data
const deletable = computed(() => !!s.value && (s.value.addedAt || s.value.kind === 'scrape' || s.value.kind === 'syslog'))
const HUB = computed(() => src.endpoints.value)
// The source name goes to the settings header
const page = inject('settingsPage')
watch(() => s.value?.name ?? '', (name) => (page.value = name), { immediate: true })
onUnmounted(() => (page.value = ''))
const status = computed(() => (s.value ? SOURCE_STATUS[s.value.status] : null))
const project = computed(() => (s.value?.project ? (src.projectById(s.value.project) ?? { name: s.value.project, letter: '?', tint: 'ink' }) : null))
const kind = computed(() => (s.value ? KINDS[s.value.kind] : null))
const date = (iso) => new Date(iso).toLocaleDateString(localeTag(), { day: 'numeric', month: 'long', year: 'numeric' })

// ——— Tabs ———
const tabs = computed(() => {
  if (!s.value) return []
  const out = []
  if (s.value.families.length) out.push({ value: 'metrics', label: t('sources.view.tabMetrics', { n: s.value.families.length }) })
  if (s.value.logs) out.push({ value: 'logs', label: t('sources.signal.logsTitle') })
  out.push({ value: 'attrs', label: t('sources.view.tabAttrs') })
  if (s.value.families.length) out.push({ value: 'rules', label: s.value.rules.length ? t('sources.view.tabRulesN', { n: s.value.rules.length }) : t('sources.view.tabRules') })
  out.push({ value: 'connect', label: t('sources.view.tabConnect') })
  return out
})
const tab = computed({
  get: () => (tabs.value.some((x) => x.value === route.query.tab) ? route.query.tab : tabs.value[0]?.value),
  set: (v) => router.replace({ query: { ...route.query, tab: v } }),
})

// ——— Charts ———
const rates = computed(() => (s.value ? src.rates.value[s.value.id] : null))
const charts = computed(() => {
  if (!s.value) return []
  const out = []
  if (s.value.pointsPerSec) out.push({ key: 'points', title: t('sources.signal.metricsTitle'), unit: t('sources.units.points'), values: rates.value.points, now: s.value.pointsPerSec })
  if (s.value.linesPerSec) out.push({ key: 'lines', title: t('sources.signal.logsTitle'), unit: t('sources.units.lines'), values: rates.value.lines, now: s.value.linesPerSec })
  if (s.value.spansPerSec) out.push({ key: 'spans', title: t('sources.signal.tracesTitle'), unit: t('sources.units.spans'), values: rates.value.spans, now: s.value.spansPerSec })
  return out
})

// ——— Metrics ———
const families = computed(() => {
  if (!s.value) return []
  const total = s.value.rawSeries || 1
  return [...s.value.families]
    .map((f) => {
      const eff = effectiveSeries(f, s.value.rules)
      return { ...f, eff, dropped: eff === 0, share: f.series / total }
    })
    .sort((a, b) => b.series - a.series)
})
// Metrics where one label inflates the number of series
const heavy = computed(() =>
  families.value
    .filter((f) => f.eff >= HEAVY_SERIES && f.heavy)
    .flatMap((f) => Object.entries(f.heavy).filter(([label]) => !s.value.rules.some((r) => r.type === 'drop_label' && r.pattern === label)).map(([label, values]) => ({ family: f, label, values }))),
)
function quickRule(type, pattern) {
  const rules = [...s.value.rules, { id: uid('rl'), type, pattern, enabled: true }]
  run(() => src.saveRules(s.value.id, rules))
}
function removeRuleFor(f) {
  run(() => src.saveRules(s.value.id, s.value.rules.filter((r) => !(r.type === 'drop_metric' && ruleMatches(r, f)))))
}

// ——— Logs ———
const logServices = computed(() => {
  if (!s.value?.logs) return []
  const list = s.value.logs.services.length ? s.value.logs.services : [s.value.name]
  const r = seeded(s.value.id)
  const weights = list.map(() => 0.4 + r())
  const sum = weights.reduce((a, b) => a + b, 0)
  return list.map((name, i) => ({ name, perSec: (s.value.linesPerSec * weights[i]) / sum, errors: Math.round(r() * 4 * 10) / 10 }))
})
const logsLink = computed(() => ({ path: '/logs', query: s.value?.logs?.services.length ? { name: s.value.logs.services.join(','), ...(s.value.project && { project: s.value.project }) } : {} }))

const tracesLink = computed(() => ({ path: '/traces', query: s.value?.traces?.services.length ? { service: s.value.traces.services.join(','), ...(s.value.project && { project: s.value.project }) } : {} }))

// ——— Attributes ———
const hubLabels = computed(() => {
  const x = s.value
  if (!x) return {}
  const out = { source: x.name, project: x.project ?? '—' }
  if (x.via) out.host = x.via.join(', ')
  if (x.kind === 'scrape') Object.assign(out, x.resource)
  // A service may have several containers: each series has its own
  if (x.scrape?.container) Object.assign(out, { container: '…', service: shortGroup(x.scrape.container), instance: '…' })
  return out
})

// ——— Filters ———
const draftRules = ref([])
watch(
  () => s.value?.id,
  () => (draftRules.value = JSON.parse(JSON.stringify(s.value?.rules ?? []))),
  { immediate: true },
)
watch(
  () => s.value?.rules,
  (r) => (draftRules.value = JSON.parse(JSON.stringify(r ?? []))),
  { deep: true },
)
const dirty = computed(() => JSON.stringify(draftRules.value) !== JSON.stringify(s.value?.rules ?? []))
const draftTotal = computed(() => (s.value ? s.value.families.reduce((a, f) => a + effectiveSeries(f, draftRules.value), 0) : 0))
const ruleEffect = (rule) => {
  if (!s.value || !rule.pattern?.trim()) return null
  const matched = s.value.families.filter((f) => ruleMatches(rule, f))
  const saved = matched.reduce((a, f) => a + f.series - effectiveSeries(f, [rule]), 0)
  return { matched: matched.length, saved }
}
const labelHints = computed(() => [...new Set((s.value?.families ?? []).flatMap((f) => f.labels))].filter((l) => l !== 'le'))
function addRule() {
  draftRules.value.push({ id: uid('rl'), type: 'drop_metric', pattern: '', enabled: true })
}
function applyRules() {
  run(() => src.saveRules(s.value.id, draftRules.value.filter((r) => r.pattern.trim())))
}

// ——— Connecting ———
const scrapeRun = ref(null)
async function scrapeNow() {
  scrapeRun.value = 'running'
  scrapeRun.value = await src.scrapeNow(s.value.id).catch((e) => ({ ok: false, error: e.text ?? String(e) }))
}
const connectSnippet = computed(() => {
  const x = s.value
  if (!x) return null
  const token = x.token ? `${x.token.prefix}…` : `<${t('sources.view.tokenPlaceholder')}>`
  if (x.kind === 'otlp') {
    const grpc = x.transport === 'gRPC'
    const exp = grpc ? 'otlp/kazami' : 'otlphttp/kazami'
    return { lang: 'yaml', title: t('sources.view.snippetExporter'), code: ['exporters:', `  ${exp}:`, `    endpoint: ${grpc ? HUB.value.otlpGrpc : HUB.value.otlpHttp}`, '    headers:', `      Authorization: Bearer ${token}`].join('\n') }
  }
  if (x.kind === 'remote_write') return { lang: 'yaml', title: 'prometheus.yml', code: ['remote_write:', `  - url: ${HUB.value.remoteWrite}`, '    authorization:', `      credentials: ${token}`].join('\n') }
  if (x.scrape?.type) return null // the agent reads the program itself: another Prometheus has no use for this address
  if (x.kind === 'scrape') {
    return {
      lang: 'yaml',
      title: x.via ? t('sources.view.snippetAgent') : t('sources.view.snippetScrape'),
      code: [`- job_name: ${x.resource.job}`, `  scrape_interval: ${x.interval}s`, `  scrape_timeout: ${x.scrape.timeout}s`, `  metrics_path: ${new URL(x.scrape.url).pathname}`, '  static_configs:', `    - targets: ['${new URL(x.scrape.url).host}']`].join('\n'),
    }
  }
  return { lang: 'shell', title: 'rsyslog', code: `*.* @${HUB.value.syslog || `${HUB.value.url.replace(/^https?:\/\//, '')}:514`}` }
})

// ——— Actions ———
const bindOpen = ref(false)
const scrapeOpen = ref(false)
const confirmDrop = ref(false)
async function drop() {
  if (await run(() => (deletable.value ? src.remove(s.value.id) : src.reject(s.value.id)))) router.push('/settings/sources')
}
</script>

<template>
  <div v-if="!s" class="src src--missing">
    <h2>{{ t('sources.view.notFound') }}</h2>
    <p>{{ t('sources.view.notFoundText') }}</p>
    <UiButton variant="ghost" as="RouterLink" to="/settings/sources">{{ t('sources.view.allSources') }}</UiButton>
  </div>

  <div v-else class="src">
    <header class="src__head">
      <div class="src__title">
        <UiStatusDot :status="status.dot" />
        <h2>{{ s.name }}</h2>
        <KindBadge :kind="s.kind" :transport="s.transport" />
        <UiBadge v-if="s.status !== 'ok'" :tone="status.tone">{{ status.label }}</UiBadge>
      </div>
      <p class="src__meta tnum">
        <template v-if="project">
          <UiLetterBadge :letter="project.letter" :tint="project.tint" size="xs" />
          {{ project.name }} ·
        </template>
        {{ [s.via && t('sources.polledBy', { hosts: s.via.join(', ') }), s.addr, s.version].filter(Boolean).join(' · ') }} · {{ t('sources.since', { date: date(s.firstSeen) }) }} · {{ lastSeen(s) }}
      </p>
      <div v-if="s.tags.length" class="src__tags"><UiTag v-for="tag in s.tags" :key="tag" :tag="tag" /></div>

      <div v-if="may" class="src__actions">
        <UiButton v-if="!s.project" variant="primary" size="sm" @click="bindOpen = true"><Link2 />{{ t('sources.view.bindToProject') }}</UiButton>
        <UiButton v-else variant="ghost" size="sm" @click="bindOpen = true"><Pencil />{{ t('sources.view.projectAndName') }}</UiButton>
        <UiButton v-if="s.status !== 'revoked'" variant="ghost" size="sm" :disabled="busy" @click="run(() => src.setPaused(s.id, !s.paused))">
          <component :is="s.paused ? Play : Pause" />{{ s.paused ? t('sources.view.resume') : t('sources.view.pause') }}
        </UiButton>
        <UiButton v-if="s.logs" variant="quiet" size="sm" as="RouterLink" :to="logsLink"><FileText />{{ t('sources.signal.logsTitle') }}</UiButton>
        <UiButton v-if="s.traces && tracesOn" variant="quiet" size="sm" as="RouterLink" :to="tracesLink"><Workflow />{{ t('sources.signal.tracesTitle') }}</UiButton>
        <span class="src__spacer" />
        <UiButton v-if="!confirmDrop" variant="quiet" size="sm" @click="confirmDrop = true">
          <component :is="deletable ? Trash2 : Ban" />{{ deletable ? t('common.delete') : t('sources.actions.stopAccepting') }}
        </UiButton>
        <UiButton v-else variant="primary" size="sm" class="src__danger" @click="drop">
          {{ deletable ? t('sources.view.deleteConfirm') : t('sources.view.stopConfirm') }}
        </UiButton>
      </div>
    </header>

    <p v-if="error || fam.failed.value" class="src__err" role="alert">{{ error || fam.failed.value }}</p>

    <div v-if="!s.project" class="src__banner">
      <AlertTriangle :size="16" />
      <p>{{ t('sources.view.unboundBanner') }}</p>
      <UiButton v-if="may" variant="ghost" size="sm" @click="bindOpen = true">{{ t('sources.actions.bind') }}</UiButton>
    </div>
    <div v-else-if="s.status === 'stale'" class="src__banner is-crit">
      <AlertTriangle :size="16" />
      <p>{{ kind.mode === 'push' ? t('sources.view.stalePush', { n: s.lastMin }) : t('sources.view.stalePull', { n: s.lastMin }) }}</p>
    </div>
    <div v-else-if="s.status === 'error'" class="src__banner is-crit">
      <AlertTriangle :size="16" />
      <p>{{ t('sources.view.errorBanner', { error: scrapeError(s.scrape) }) }}</p>
      <UiButton v-if="may && s.scrape && s.scrape.lastCode !== 'host' && !s.scrape.labeled" variant="ghost" size="sm" @click="scrapeOpen = true">{{ t('common.edit') }}</UiButton>
    </div>
    <div v-else-if="s.status === 'revoked'" class="src__banner">
      <AlertTriangle :size="16" />
      <p>{{ t('sources.view.revokedBanner', { name: s.token.name }) }}</p>
      <UiButton variant="ghost" size="sm" as="RouterLink" to="/settings/sources?tab=tokens">{{ t('sources.view.tokensLink') }}</UiButton>
    </div>

    <div class="src__stats">
      <div v-if="s.families.length" class="sstat">
        <span>{{ t('sources.activeSeries') }}</span>
        <b class="tnum">{{ seriesText(s.series) }}</b>
        <small v-if="s.series < s.rawSeries" class="tnum">{{ t('sources.view.filteredOut', { n: seriesText(s.rawSeries - s.series) }) }}</small>
        <small v-else>{{ t('sources.metricsCount', s.families.length) }}</small>
      </div>
      <div v-for="c in charts" :key="c.key" class="sstat">
        <span>{{ c.title }}</span>
        <b class="tnum">{{ s.status === 'ok' || s.status === 'unknown' ? rate(c.now) : '0' }} <small>{{ c.unit }}</small></b>
      </div>
      <div class="sstat">
        <span>{{ s.kind === 'scrape' ? t('sources.view.scrapeTitle') : t('sources.view.pushTitle') }}</span>
        <b class="tnum">{{ s.interval ? t('sources.units.sec', { n: s.interval }) : t('sources.view.stream') }}</b>
        <small v-if="s.scrape" class="tnum">{{ t('sources.view.lastScrape', { n: num(s.scrape.durationMs) }) }}</small>
        <small v-else>{{ kind.mode === 'push' ? t('sources.view.pushesItself') : '' }}</small>
      </div>
    </div>

    <div v-if="charts.length" class="src__charts" :style="{ '--n': charts.length }">
      <section v-for="c in charts" :key="c.key" class="src__chart">
        <h2>{{ c.title }}, {{ c.unit }}</h2>
        <TimeChart :series="[{ name: c.title, values: c.values }]" :labels="src.timeline.value.axis" :decimals="0" :height="150" />
      </section>
    </div>

    <section v-if="services.length" class="src__services">
      <h2>{{ t('services.source.services') }}</h2>
      <ServiceCards :services="services" />
    </section>

    <div class="src__tabs">
      <UiSegmented v-model="tab" :options="tabs" size="sm" :label="t('sources.section')" />
    </div>

    <!-- Metrics -->
    <section v-if="tab === 'metrics'">
      <div v-for="h in heavy" :key="h.family.name + h.label" class="heavy">
        <AlertTriangle :size="16" />
        <p>
          <template v-for="(part, i) in richText('sources.view.heavy', { label: h.label, metric: h.family.name }, { values: num(h.values), series: seriesCount(h.family.eff), share: Math.round(h.family.share * 100) }, h.values)" :key="i"><code v-if="part.code">{{ part.code }}</code><template v-else>{{ part.text }}</template></template>
        </p>
        <UiButton v-if="may" variant="ghost" size="sm" :disabled="busy" @click="quickRule('drop_label', h.label)">{{ t('sources.view.heavyAction', { label: h.label, series: seriesCount(Math.ceil(h.family.eff / h.values)) }) }}</UiButton>
      </div>

      <div class="mtable">
        <div class="mtable__head">
          <span>{{ t('sources.view.colMetric') }}</span>
          <span>{{ t('sources.view.colType') }}</span>
          <span>{{ t('sources.view.colLabels') }}</span>
          <span class="is-num">{{ t('sources.list.colSeries') }}</span>
          <span />
        </div>
        <div v-for="f in families" :key="f.name" class="mrow" :class="{ 'is-dropped': f.dropped }">
          <span class="mrow__name">
            <RouterLink v-if="!f.dropped" :to="{ path: '/metrics', query: { q: f.name } }">{{ f.name }}</RouterLink>
            <s v-else>{{ f.name }}</s>
            <small>{{ f.help }}</small>
          </span>
          <span class="mrow__type">{{ METRIC_TYPES[f.type] ?? f.type }}</span>
          <span class="mrow__labels">
            <span v-for="l in f.labels" :key="l" class="k-chip" :class="{ 'is-heavy': f.heavy?.[l] && !s.rules.some((r) => r.type === 'drop_label' && r.pattern === l) }">{{ l }}</span>
          </span>
          <span class="mrow__series is-num">
            <span class="tnum">
              <template v-if="f.dropped">{{ t('sources.view.notAccepted') }}</template>
              <template v-else-if="f.eff < f.series"><s>{{ seriesText(f.series) }}</s> {{ seriesText(f.eff) }}</template>
              <template v-else>{{ seriesText(f.series) }}</template>
            </span>
            <i :style="{ width: `${Math.max(2, f.share * 100)}%` }" :class="{ 'is-heavy': f.eff >= HEAVY_SERIES }" />
          </span>
          <span v-if="may" class="mrow__act">
            <UiButton v-if="!f.dropped" variant="quiet" size="sm" @click="quickRule('drop_metric', f.name)">{{ t('sources.actions.stopAccepting') }}</UiButton>
            <UiButton v-else variant="quiet" size="sm" @click="removeRuleFor(f)">{{ t('sources.actions.restore') }}</UiButton>
          </span>
        </div>
      </div>
    </section>

    <!-- Logs -->
    <section v-else-if="tab === 'logs'">
      <ul class="logsvc">
        <li v-for="l in logServices" :key="l.name">
          <RouterLink :to="{ path: '/logs', query: { name: l.name, ...(s.project && { project: s.project }) } }">
            <b>{{ l.name }}</b>
            <span class="tnum">{{ t('sources.view.logLine', { rate: rate(l.perSec), errors: num(l.errors, 1) }) }}</span>
          </RouterLink>
        </li>
      </ul>
      <UiButton variant="ghost" size="sm" as="RouterLink" :to="logsLink" class="logsvc__all"><FileText />{{ t('sources.view.openLogs') }}</UiButton>
    </section>

    <!-- Attributes -->
    <section v-else-if="tab === 'attrs'" class="attrs">
      <div>
        <h3>{{ t('sources.view.resourceAttrs') }}</h3>
        <p>{{ t('sources.view.resourceAttrsHint') }}</p>
        <dl>
          <template v-for="(v, k) in s.resource" :key="k">
            <dt>{{ k }}</dt>
            <dd>{{ v }}</dd>
          </template>
        </dl>
      </div>
      <div>
        <h3>{{ t('sources.view.hubLabels') }}</h3>
        <p>{{ t('sources.view.hubLabelsHint') }}</p>
        <dl>
          <template v-for="(v, k) in hubLabels" :key="k">
            <dt>{{ k }}</dt>
            <dd>{{ v }}</dd>
          </template>
        </dl>
      </div>
    </section>

    <!-- Filters -->
    <section v-else-if="tab === 'rules'" class="rules">
      <p class="rules__hint">{{ t('sources.view.rulesHint') }}</p>
      <div v-for="(r, i) in draftRules" :key="r.id" class="rule" :class="{ 'is-off': r.enabled === false }">
        <button type="button" class="k-switch" :aria-pressed="r.enabled !== false" :title="t('sources.view.ruleToggle')" @click="r.enabled = r.enabled === false"><i /></button>
        <UiSelect v-model="r.type" :options="RULE_TYPES" size="sm" />
        <input v-model="r.pattern" class="k-input is-mono" :list="r.type === 'drop_label' ? 'rule-labels' : 'rule-metrics'" :placeholder="r.type === 'drop_label' ? t('sources.view.rulePlaceholderLabel') : t('sources.view.rulePlaceholderMetric')" spellcheck="false" />
        <span class="rule__effect tnum">
          <template v-if="ruleEffect(r)?.matched">{{ t('sources.view.ruleSaved', { n: seriesText(ruleEffect(r).saved) }) }} · {{ t('sources.metricsCount', ruleEffect(r).matched) }}</template>
          <template v-else-if="r.pattern">{{ t('sources.view.ruleNoMatch') }}</template>
        </span>
        <UiButton variant="quiet" size="sm" :title="t('common.delete')" icon-only @click="draftRules.splice(i, 1)"><Trash2 /></UiButton>
      </div>
      <datalist id="rule-labels"><option v-for="l in labelHints" :key="l" :value="l" /></datalist>
      <datalist id="rule-metrics"><option v-for="f in s.families" :key="f.name" :value="f.name" /></datalist>
      <p v-if="!draftRules.length" class="rules__empty">{{ t('sources.view.rulesEmpty') }}</p>

      <div class="rules__foot">
        <UiButton variant="ghost" size="sm" @click="addRule"><Plus />{{ t('sources.view.addRule') }}</UiButton>
        <span class="rules__total tnum">
          {{ t('sources.view.seriesTotal') }} {{ seriesText(s.rawSeries) }} → <b>{{ seriesText(draftTotal) }}</b>
          <template v-if="draftTotal < s.rawSeries"> (−{{ Math.round((1 - draftTotal / s.rawSeries) * 100) }} %)</template>
        </span>
        <UiButton v-if="may" variant="primary" size="sm" :disabled="!dirty || busy" @click="applyRules">{{ t('sources.view.apply') }}</UiButton>
      </div>
    </section>

    <!-- Connection -->
    <section v-else class="conn">
      <dl class="conn__facts">
        <dt>{{ t('sources.list.colKind') }}</dt>
        <dd>{{ kind.label }} — {{ kind.hint }}</dd>
        <template v-if="s.scrape">
          <dt>{{ t('sources.scrape.by') }}</dt>
          <dd>{{ s.via ? t('sources.scrape.byHostNamed', { host: s.via.join(', ') }) : t('sources.scrape.byHub') }}</dd>
          <template v-if="s.scrape.container">
            <dt>{{ t('sources.scrape.container') }}</dt>
            <dd>{{ groupText(s.scrape.container) }}<UiBadge v-if="s.scrape.labeled" tone="muted">{{ t('sources.scrape.labeled') }}</UiBadge></dd>
          </template>
          <dt>{{ t('sources.view.address') }}</dt>
          <dd class="is-mono">{{ s.scrape.url }}</dd>
          <template v-if="s.scrape.type && s.scrape.auth !== 'none'">
            <dt>{{ t('sources.scrape.auth') }}</dt>
            <dd>{{ [s.scrape.username, s.scrape.secretFile ? t('sources.view.secretFile', { path: `/etc/kazami/secrets/${s.scrape.secretFile}` }) : t('sources.view.secretHub'), s.scrape.tls && 'TLS'].filter(Boolean).join(' · ') }}</dd>
          </template>
          <template v-if="s.scrape.params">
            <dt>{{ t('sources.view.params') }}</dt>
            <dd class="is-mono">{{ s.scrape.params }}</dd>
          </template>
          <dt>{{ t('sources.view.intervalTimeout') }}</dt>
          <dd class="tnum">{{ t('sources.units.sec', { n: s.interval }) }} · {{ t('sources.units.sec', { n: s.scrape.timeout }) }}</dd>
        </template>
        <template v-else>
          <dt>{{ t('sources.view.hubReceiver') }}</dt>
          <dd class="is-mono">{{ s.kind === 'otlp' ? (s.transport === 'gRPC' ? HUB.otlpGrpc : HUB.otlpHttp) : s.kind === 'remote_write' ? HUB.remoteWrite : HUB.syslog }}</dd>
          <template v-if="s.senders?.length">
            <dt>{{ t('sources.view.senders') }}</dt>
            <dd class="is-mono">{{ s.senders.join(', ') }}</dd>
          </template>
          <dt>{{ t('sources.view.token') }}</dt>
          <dd>
            <template v-if="s.token">
              {{ s.token.name }} · <code>{{ s.token.prefix }}…</code>
              <UiBadge v-if="s.token.revoked" tone="muted">{{ t('sources.tokens.revoked') }}</UiBadge>
            </template>
            <template v-else>{{ t('sources.view.noToken') }}</template>
          </dd>
        </template>
        <template v-if="s.version">
          <dt>{{ s.kind === 'scrape' ? t('sources.view.exporter') : t('sources.view.sender') }}</dt>
          <dd>{{ s.version }}</dd>
        </template>
        <template v-if="!s.scrape">
          <dt>{{ t('sources.view.senderAddr') }}</dt>
          <dd class="tnum">{{ s.addr }}</dd>
        </template>
      </dl>

      <div v-if="s.scrape" class="conn__scrape">
        <UiButton v-if="may && !(s.via?.length > 1)" variant="ghost" size="sm" @click="scrapeOpen = true"><Pencil />{{ t('sources.scrape.edit') }}</UiButton>
        <UiButton v-if="may && !s.via" variant="ghost" size="sm" :disabled="scrapeRun === 'running' || s.paused" @click="scrapeNow">
          <LoaderCircle v-if="scrapeRun === 'running'" class="spin" />{{ t('sources.view.scrapeNow') }}
        </UiButton>
        <span v-if="scrapeRun?.ok" class="is-ok tnum">200 OK · {{ t('sources.units.ms', { n: scrapeRun.durationMs }) }} · {{ seriesCount(scrapeRun.samples) }}</span>
        <span v-else-if="scrapeRun && scrapeRun !== 'running'" class="is-err">{{ scrapeRun.error }}</span>
      </div>

      <UiCodeBlock v-if="connectSnippet" :code="connectSnippet.code" :lang="connectSnippet.lang" :title="connectSnippet.title" />
    </section>

    <BindSourceModal v-model:open="bindOpen" :source="s" />
    <ScrapeModal v-if="s.scrape" v-model:open="scrapeOpen" :source="s" />
  </div>
</template>

<style scoped>
.src__services {
  margin-bottom: 24px;
}

.src__services h2 {
  margin-bottom: 10px;
  font-size: 15px;
  font-weight: 500;
}

.src__err {
  margin: 12px 0;
  font-size: 12.5px;
  color: var(--status-crit);
}

.src {
  container-type: inline-size;
}

.src--missing {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
}

.src--missing p {
  color: var(--color-slate-gray);
}

.src__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.src__title h2,
.src--missing h2 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.src__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  margin-top: 6px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.src__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 8px;
}

.src__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 16px;
}

.src__spacer {
  flex: 1;
}

.src__danger {
  background: var(--status-crit);
}

.src__banner {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 18px;
  padding: 12px 14px 12px 16px;
  border-radius: 14px;
  font-size: 13px;
  color: var(--warn-deep);
  background: color-mix(in srgb, var(--status-warn) 10%, transparent);
}

.src__banner.is-crit {
  color: var(--status-crit);
  background: color-mix(in srgb, var(--status-crit) 8%, transparent);
}

.src__banner p {
  flex: 1;
  color: var(--color-ink-soft);
}

.src__stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 10px;
  margin: 20px 0 12px;
}

.sstat {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  padding: 14px 16px;
  border-radius: 16px;
  background: var(--surface-card-mist);
}

.sstat > span {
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

.sstat > small {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.src__charts {
  display: grid;
  grid-template-columns: repeat(var(--n), minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 20px;
}

.src__chart {
  padding: 14px 14px 6px;
  border-radius: 16px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.src__chart h2 {
  margin: 0 4px 8px;
  font-size: 13px;
  font-weight: 500;
}

.src__tabs {
  margin-bottom: 14px;
}

/* ——— Metrics ——— */
.heavy {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
  padding: 12px 14px 12px 16px;
  border-radius: 14px;
  color: var(--warn-deep);
  background: color-mix(in srgb, var(--status-warn) 10%, transparent);
}

.heavy svg {
  flex: none;
}

.heavy p {
  flex: 1;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-ink-soft);
}

.heavy code,
.mrow__name a,
.mrow__name s,
.attrs dl,
.conn .is-mono,
.conn code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
}

.heavy code {
  font-size: 12px;
}

.mtable {
  border-radius: 16px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  overflow: hidden;
}

.mtable__head,
.mrow {
  display: grid;
  grid-template-columns: minmax(240px, 2fr) 100px minmax(0, 1.6fr) 150px 120px;
  gap: 14px;
  align-items: center;
  padding: 0 16px;
}

.mtable__head {
  height: 38px;
  font-size: 12px;
  color: var(--color-slate-gray);
  background: var(--color-fog-white);
}

.is-num {
  text-align: right;
}

.mrow {
  min-height: 54px;
  padding-top: 8px;
  padding-bottom: 8px;
  border-top: 1px solid var(--border-hairline);
  font-size: 13px;
}

.mrow.is-dropped {
  color: var(--color-ash-gray);
}

.mrow__name {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  font-size: 12.5px;
}

.mrow__name a {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--blue-accent);
  text-decoration: none;
}

.mrow__name a:hover {
  text-decoration: underline;
}

.mrow__name small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.mrow__type {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.mrow__labels {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.mrow__labels .is-heavy {
  color: var(--warn-deep);
  background: color-mix(in srgb, var(--status-warn) 18%, transparent);
}

.mrow__series {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 5px;
}

.mrow__series s {
  color: var(--color-ash-gray);
}

.mrow__series i {
  display: block;
  height: 4px;
  max-width: 100%;
  border-radius: 2px;
  background: var(--color-ink-black);
  opacity: 0.25;
}

.mrow__series i.is-heavy {
  background: var(--status-warn);
  opacity: 1;
}

.mrow__act {
  display: flex;
  justify-content: flex-end;
}

/* ——— Logs ——— */
.logsvc {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 10px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.logsvc a {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 14px 16px;
  border-radius: 14px;
  color: inherit;
  text-decoration: none;
  background: var(--surface-card-mist);
  transition: background 0.15s;
}

.logsvc a:hover {
  background: var(--active-bg);
}

.logsvc b {
  font-weight: 500;
}

.logsvc span {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.logsvc__all {
  margin-top: 12px;
}

/* ——— Attributes ——— */
.attrs {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 20px;
}

.attrs h3 {
  font-size: 14px;
  font-weight: 500;
}

.attrs p {
  margin: 4px 0 10px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.attrs dl {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 8px 18px;
  margin: 0;
  padding: 14px 16px;
  border-radius: 14px;
  font-size: 12.5px;
  background: var(--color-fog-white);
}

.attrs dt {
  color: var(--color-slate-gray);
}

.attrs dd {
  margin: 0;
  overflow-wrap: anywhere;
}

/* ——— Filters ——— */
.rules {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.rules__hint {
  margin-bottom: 6px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.rule {
  display: grid;
  grid-template-columns: auto 200px minmax(0, 1fr) 220px auto;
  gap: 10px;
  align-items: center;
}

.rule.is-off > :not(.k-switch) {
  opacity: 0.5;
}

.rule .k-input {
  height: 30px;
}

.rule__effect {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.rules__empty {
  font-size: 13px;
  color: var(--color-ash-gray);
}

.rules__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  margin-top: 8px;
  padding-top: 14px;
  border-top: 1px solid var(--border-hairline);
}

.rules__total {
  flex: 1;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.rules__total b {
  font-weight: 500;
  color: var(--color-ink-black);
}

/* ——— Connection ——— */
.conn {
  display: flex;
  flex-direction: column;
  gap: 16px;
  max-width: 820px;
}

.conn__facts {
  display: grid;
  grid-template-columns: 180px minmax(0, 1fr);
  gap: 10px 18px;
  margin: 0;
  font-size: 13px;
}

.conn__facts dt {
  color: var(--color-slate-gray);
}

.conn__facts dd {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin: 0;
  overflow-wrap: anywhere;
}

.conn .is-mono,
.conn code {
  font-size: 12.5px;
}

.conn__scrape {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 12.5px;
}

.is-err {
  color: var(--status-crit);
}

.is-ok {
  color: var(--status-ok);
}

.spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@container (max-width: 900px) {
  .mtable__head {
    display: none;
  }

  .mrow {
    grid-template-columns: minmax(0, 1fr) 120px;
  }

  .mrow__type,
  .mrow__labels,
  .mrow__act {
    display: none;
  }

  .attrs {
    grid-template-columns: minmax(0, 1fr);
  }

  .rule {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .rule > :nth-child(3) {
    grid-column: 1 / -1;
    grid-row: 2;
  }

  .rule__effect {
    display: none;
  }

  .src__charts {
    grid-template-columns: minmax(0, 1fr);
  }

  .conn__facts {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }

  .conn__facts dd {
    margin-bottom: 8px;
  }

  .heavy {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
