<script setup>
import { computed, ref, watch } from 'vue'
import { Plus, Trash2, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import PromqlEditor from '@/components/metrics/PromqlEditor.vue'
import TimeChart from '@/components/charts/TimeChart.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import AlertLabels from './AlertLabels.vue'
import RuleCountFields from './RuleCountFields.vue'
import RuleLogFields from './RuleLogFields.vue'
import RuleLogPreview from './RuleLogPreview.vue'
import { useAlerting, useLogRulePreview, useRouting, useRulePreview } from '@backend/alerting'
import { useAction } from '@/composables/useAction'
import { FOR_OPTIONS, OPS, SEVERITIES, TPL_VARS, forLabel, newLogCondition, renderTemplate, ruleExpr, thresholdUnit, tplText } from '@/lib/alerting'
import { peakOf } from '@/lib/chart'
import { singleProblem } from '@/lib/logCount'
import { legendNames, unitFormat } from '@/lib/promql/format'
import { clock } from '@/lib/time'
import { t } from '@/i18n'

// Alert rule: what to check (metrics or new log lines), condition, severity
// and notification text.
// On the right is what the rule sees right now: a chart with the threshold, which series
// will fire and which channels the notification will go to.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  rule: { type: Object, default: null },
  project: { type: String, default: null }, // which project to suggest a new rule for
  preset: { type: Object, default: null }, // what to fill a new rule with
})

const al = useAlerting()
const { busy, error, fields, run } = useAction()
const draft = ref(null)

// Each kind has its own query and threshold: 80 % for a metric must not become 80 lines
const START = { metric: { query: '', op: '>', threshold: 80 }, log: { query: '', op: '>=', threshold: 1 }, count: { query: 'level:error | count by name', op: '>', threshold: 100 } }
let kept = START

watch(open, (v) => {
  if (!v) return
  error.value = ''
  fields.value = {}
  kept = START
  draft.value = props.rule
    ? { project: null, ...JSON.parse(JSON.stringify({ ...props.rule, kind: props.rule.kind ?? 'metric', log: props.rule.log ?? newLogCondition() })) }
    : { project: props.project ?? al.ruleScopes.value[0]?.value ?? null, name: '', kind: 'metric', log: newLogCondition(), query: '', op: '>', threshold: 80, for: 300000, severity: 'warning', summary: '', labels: [], enabled: true, ...(props.preset && JSON.parse(JSON.stringify(props.preset))) }
}, { immediate: true })

const KINDS = [
  { value: 'metric', label: t('alerts.log.kindMetric') },
  { value: 'log', label: t('alerts.log.kindLog') },
  { value: 'count', label: t('alerts.count.kind') },
]
const isLog = computed(() => draft.value?.kind === 'log')
const isCount = computed(() => draft.value?.kind === 'count')
function setKind(kind) {
  const d = draft.value
  if (d.kind === kind) return
  kept = { ...kept, [d.kind]: { query: d.query, op: d.op, threshold: d.threshold } }
  Object.assign(d, { kind, ...kept[kind] })
}

const TEMPLATES = [
  { label: t('alerts.rule.tpl.cpu'), query: 'host_cpu_usage_percent', op: '>', threshold: 90, name: t('alerts.demo.rules.cpu.name'), summary: 'CPU {{host}} — {{value}}' },
  { label: t('alerts.rule.tpl.disk'), query: 'host_disk_usage_percent', op: '>', threshold: 85, name: t('alerts.rule.tplName.disk'), summary: '{{host}} {{mount}}: {{value}}' },
  { label: t('alerts.rule.tpl.storage'), query: 'host_storage_health', op: '<', threshold: 1, name: t('alerts.rule.tplName.storage'), summary: tplText('alerts.rule.tplSummary.storage') },
  { label: t('alerts.rule.tpl.mem'), query: 'container_memory_rss_bytes / container_memory_limit_bytes * 100', op: '>', threshold: 90, name: t('alerts.demo.rules.mem.name'), summary: tplText('alerts.rule.tplSummary.mem') },
  { label: t('alerts.rule.tpl.restarts'), query: 'increase(container_restarts_total[15m])', op: '>', threshold: 2, name: t('alerts.rule.tplName.restarts'), summary: tplText('alerts.rule.tplSummary.restarts') },
  { label: t('alerts.rule.tpl.logErrors'), query: 'sum by (host, project) (rate(log_lines_total{level="error"}[5m])) * 60', op: '>', threshold: 5, name: t('alerts.rule.tplName.logErrors'), summary: tplText('alerts.rule.tplSummary.logErrors') },
  { label: t('alerts.rule.tpl.hostDown'), query: 'host_up', op: '==', threshold: 0, name: t('alerts.demo.rules.agent.name'), summary: tplText('alerts.demo.rules.agent.summary') },
  { label: t('alerts.rule.tpl.target'), query: 'up', op: '==', threshold: 0, name: t('alerts.rule.tplName.target'), summary: tplText('alerts.rule.tplSummary.target') },
]
function useTemplate(tp) {
  const d = draft.value
  Object.assign(d, { query: tp.query, op: tp.op, threshold: tp.threshold })
  if (!d.name.trim()) d.name = tp.name
  if (!d.summary.trim()) d.summary = tp.summary
}

const TPL_HINT = t('alerts.rule.summaryHint', TPL_VARS)
const COND_OPTIONS = [{ value: '', label: t('alerts.rule.hasData') }, ...OPS.map((o) => ({ value: o, label: o }))]
const condOptions = computed(() => (isCount.value ? COND_OPTIONS.slice(1) : COND_OPTIONS))
const badCount = computed(() => isCount.value && !!singleProblem(draft.value.query))

// ——— Preview ———
const { result, busy: looking } = useRulePreview(() => (open.value && !isLog.value && !badCount.value ? draft.value : null))
const { result: found, busy: searching } = useLogRulePreview(() => (open.value && isLog.value ? draft.value : null))
const format = computed(() => {
  const top = peakOf((result.value?.series ?? []).map((s) => s.values), Math.abs)
  return { ...unitFormat(result.value?.unit ?? 'none', top), top }
})
const chart = computed(() => {
  const { series = [], times = [] } = result.value ?? {}
  if (!series.length) return null
  const names = legendNames(series)
  const { scale, suffix, top } = format.value
  return {
    series: series.map((s, k) => ({ name: names[k], values: s.values.map((v) => (v == null ? null : v / scale)) })),
    labels: times.map((ms) => clock(ms)),
    threshold: draft.value.op && draft.value.threshold !== '' ? { value: Number(draft.value.threshold) / scale, label: `${draft.value.op} ${draft.value.threshold}` } : null,
    max: suffix === '%' && top <= 100 ? 100 : null, // percentages: a scale up to 100 if the values do not go beyond it
  }
})
const own = computed(() => ({
  ...Object.fromEntries((draft.value?.labels ?? []).filter((l) => l.key.trim()).map((l) => [l.key.trim(), l.value])),
  ...(draft.value?.project && { project: draft.value.project }),
  alertname: draft.value?.name ?? '',
  severity: draft.value?.severity ?? 'warning',
}))
const instances = computed(() => (result.value?.instances ?? []).map((i) => ({ ...i, labels: { ...i.labels, ...own.value } })))
// For a log rule the route is determined by the source of the last line found
const source = computed(() => {
  const s = isLog.value && found.value?.lines[0]?.src
  if (!s) return null
  const project = s.projectId ?? s.project?.id
  return { ...(s.host && { host: s.host }), ...(s.type === 'container' && { container: s.name }), ...(s.type === 'service' && { service: s.name }), ...(project && { project }), ...own.value }
})
const routing = useRouting(() => source.value ?? (isLog.value ? null : instances.value[0]?.labels) ?? own.value)
const routeChannels = computed(() => routing.value.channels.map((id) => al.state.channels.find((c) => c.id === id)).filter(Boolean))
const summaryPreview = computed(() =>
  instances.value[0] ? renderTemplate(draft.value.summary || draft.value.name, instances.value[0].labels, instances.value[0].valueText) : '',
)

const forOptions = computed(() => (FOR_OPTIONS.some((o) => o.value === draft.value.for) ? FOR_OPTIONS : [...FOR_OPTIONS, { value: draft.value.for, label: forLabel(draft.value.for) }]))
const scopes = computed(() => {
  const list = al.ruleScopes.value
  const { project } = draft.value
  return list.some((s) => s.value === project) ? list : [...list, { value: project, label: project ?? t('alerts.rule.everywhere') }]
})

const valid = computed(() => {
  const d = draft.value
  if (!d?.name.trim()) return false
  if (isLog.value) return d.log.words.length > 0 && Number(d.threshold) >= 1
  return d.query.trim() && !result.value?.error && !badCount.value && (!isCount.value || d.threshold !== '')
})
async function save() {
  if (!valid.value) return
  const d = draft.value
  const labels = d.labels.filter((l) => l.key.trim())
  if (await run(async () => void (await al.saveRule({ ...d, name: d.name.trim(), threshold: d.op ? Number(d.threshold) : null, labels, ...(isLog.value ? { query: '', for: 0 } : isCount.value ? { query: d.query.trim() } : { log: null }) })))) open.value = false
}
</script>

<template>
  <UiModal v-model:open="open" :width="1080" :max-height="840" :label="t('alerts.rule.title')">
    <div v-if="draft" class="redit">
      <header class="redit__head">
        <h2>{{ rule ? t('alerts.rule.title') : t('alerts.rule.newTitle') }}</h2>
        <button type="button" class="redit__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="redit__body">
        <div class="redit__form">
          <label class="k-field">
            <span>{{ t('alerts.rule.nameLabel') }}</span>
            <input v-model="draft.name" class="k-input" maxlength="120" :placeholder="t('alerts.rule.namePlaceholder')" />
            <small v-if="fields.name" class="redit__error">{{ fields.name }}</small>
          </label>

          <label v-if="scopes.length > 1" class="k-field">
            <span>{{ t('alerts.rule.scope') }}</span>
            <UiSelect v-model="draft.project" :options="scopes" />
            <small>{{ draft.project ? t('alerts.rule.scopeProjectHint') : t('alerts.rule.scopeAllHint') }}</small>
          </label>

          <div class="k-field">
            <span>{{ t('alerts.log.kind') }}</span>
            <UiSegmented :model-value="draft.kind" :options="KINDS" size="sm" :label="t('alerts.log.kind')" @update:model-value="setKind" />
          </div>

          <RuleLogFields v-if="isLog" v-model="draft" :fields="fields" />
          <RuleCountFields v-else-if="isCount" v-model="draft" :fields="fields" />

          <div v-else class="k-field">
            <span>{{ t('alerts.rule.queryLabel') }}</span>
            <PromqlEditor v-model="draft.query" :error-pos="result?.pos ?? null" :placeholder="t('alerts.rule.queryPlaceholder')" />
            <div class="redit__templates">
              <span>{{ t('alerts.rule.templates') }}</span>
              <button v-for="tp in TEMPLATES" :key="tp.label" type="button" :title="tp.query" @click="useTemplate(tp)">{{ tp.label }}</button>
            </div>
          </div>

          <div v-if="!isLog" class="redit__grid">
            <label class="k-field">
              <span>{{ t('alerts.rule.condition') }}</span>
              <span class="redit__cond">
                <UiSelect v-model="draft.op" :options="condOptions" />
                <input v-if="draft.op" v-model="draft.threshold" type="number" step="any" class="k-input" :placeholder="t('alerts.rule.threshold')" />
              </span>
              <small v-if="isCount && thresholdUnit(result?.unit)">{{ thresholdUnit(result.unit) }}</small>
            </label>
            <label class="k-field">
              <span>{{ t('alerts.rule.holds') }}</span>
              <UiSelect v-model="draft.for" :options="forOptions" />
            </label>
          </div>

          <div class="k-field">
            <span>{{ t('alerts.rule.severityLabel') }}</span>
            <UiSegmented v-model="draft.severity" :options="SEVERITIES.map((s) => ({ value: s.value, label: s.label }))" size="sm" :label="t('alerts.severity.label')" />
          </div>

          <label class="k-field">
            <span>{{ t('alerts.rule.summaryLabel') }} <small>— {{ TPL_HINT }}</small></span>
            <input v-model="draft.summary" class="k-input" :placeholder="isLog ? t('alerts.log.summaryPlaceholder') : tplText('alerts.demo.rules.disk.summary')" />
          </label>

          <div class="k-field">
            <span>{{ t('alerts.rule.extraLabels') }} <small>— {{ t('alerts.rule.extraLabelsHint') }}</small></span>
            <div v-for="(l, i) in draft.labels" :key="i" class="redit__label">
              <input v-model="l.key" class="k-input is-mono" :placeholder="t('alerts.rule.key')" spellcheck="false" />
              <input v-model="l.value" class="k-input is-mono" :placeholder="t('alerts.rule.value')" spellcheck="false" />
              <button type="button" class="redit__icon" :aria-label="t('alerts.rule.removeLabel')" @click="draft.labels.splice(i, 1)"><Trash2 :size="14" /></button>
            </div>
            <button type="button" class="redit__add" @click="draft.labels.push({ key: '', value: '' })"><Plus :size="14" />{{ t('alerts.rule.addLabel') }}</button>
            <small v-if="fields.labels" class="redit__error">{{ fields.labels }}</small>
          </div>

          <button type="button" class="k-switch" :aria-pressed="draft.enabled" @click="draft.enabled = !draft.enabled">
            <i />{{ draft.enabled ? t('alerts.rule.enabled') : t('alerts.rule.disabled') }}
          </button>
        </div>

        <aside class="redit__preview">
          <h3>{{ isLog ? t('alerts.log.previewTitle') : t('alerts.rule.previewTitle') }}</h3>
          <template v-if="isLog">
            <p v-if="!draft.log.words.length" class="redit__muted">{{ t('alerts.log.previewEmpty') }}</p>
            <p v-else-if="found?.error" class="redit__error">{{ found.error }}</p>
            <RuleLogPreview v-else-if="found" :rule="draft" :result="found" :busy="searching" />
          </template>
          <p v-else-if="!draft.query.trim() || badCount" class="redit__muted">{{ t(isCount ? 'alerts.count.previewEmpty' : 'alerts.rule.previewEmpty') }}</p>
          <p v-else-if="result?.error" class="redit__error">{{ result.error }}</p>
          <template v-else-if="result">
            <code class="redit__expr">{{ ruleExpr(draft) }}</code>
            <div v-if="chart" class="redit__chart" :class="{ 'is-old': looking }">
              <TimeChart :series="chart.series" :labels="chart.labels" :threshold="chart.threshold" :decimals="format.decimals" :max="chart.max" fill="none" :height="160" />
            </div>

            <div class="redit__state">
              <strong v-if="result.total">
                <UiStatusDot status="crit" />
                {{ t('alerts.rule.willFire', result.total) }}
              </strong>
              <strong v-else><UiStatusDot status="ok" />{{ t('alerts.rule.notFiring') }}</strong>
              <p v-if="result.fired" class="redit__muted">{{ t('alerts.rule.firedBefore', result.fired) }}</p>
            </div>
            <ul v-if="instances.length" class="redit__instances">
              <li v-for="i in instances.slice(0, 6)" :key="i.key">
                <UiBadge :tone="i.state === 'firing' ? 'crit' : 'warn'">{{ i.state === 'firing' ? t('alerts.rule.willFireBadge') : t('alerts.status.pending') }}</UiBadge>
                <AlertLabels :labels="i.labels" :limit="3" />
                <b class="tnum">{{ i.valueText }}</b>
              </li>
              <li v-if="result.total > 6" class="redit__muted">{{ t('alerts.rule.andMore', { n: result.total - 6 }) }}</li>
            </ul>

            <div v-if="summaryPreview" class="redit__msg">
              <span>{{ t('alerts.rule.message') }}</span>
              <p>{{ summaryPreview }}</p>
            </div>
          </template>

          <div v-if="al.seesNotify.value && (isLog ? draft.log.words.length : result && !result.error)" class="redit__route">
            <span>{{ t('alerts.rule.routeTo') }}</span>
            <div>
              <ChannelBadge v-for="c in routeChannels" :key="c.id" :channel="c" />
              <span v-if="!routeChannels.length" class="redit__muted">{{ t('alerts.rule.routeNowhere') }}</span>
            </div>
          </div>
        </aside>
      </div>

      <footer class="redit__foot">
        <p v-if="error && !fields.name && !fields.labels" class="redit__error redit__refused" role="alert">{{ error }}</p>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="!valid || busy" @click="save">{{ rule ? t('common.save') : t('alerts.rule.create') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.redit {
  display: flex;
  flex-direction: column;
  height: min(840px, calc(100dvh - 120px));
}

.redit__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.redit__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.redit__x,
.redit__icon {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.redit__x:hover,
.redit__icon:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.redit__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 420px;
  flex: 1;
  min-height: 0;
}

.redit__form {
  display: flex;
  flex-direction: column;
  gap: 18px;
  min-height: 0;
  overflow-y: auto;
  padding: 20px 24px 28px;
}

.redit__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.redit__cond {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}

.redit__templates {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.redit__templates button {
  height: 24px;
  padding: 0 9px;
  border-radius: 9999px;
  color: var(--color-ink-soft);
  background: var(--surface-card-mist);
}

.redit__templates button:hover {
  background: var(--active-bg);
}

.redit__label {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 32px;
  gap: 6px;
}

.redit__add {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  align-self: flex-start;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.redit__add:hover {
  color: var(--color-ink-black);
}

.k-switch {
  align-self: flex-start;
}

.redit__preview {
  --surface-card-mist: var(--color-paper-white);
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 0;
  overflow-y: auto;
  padding: 20px;
  border-left: 1px solid var(--border-hairline);
  background: var(--color-fog-white);
}

.redit__preview h3 {
  font-size: 13px;
  font-weight: 500;
}

.redit__expr {
  padding: 8px 10px;
  border-radius: 8px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
  word-break: break-all;
  color: var(--blue-accent);
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.redit__chart {
  padding: 10px 10px 4px;
  border-radius: 12px;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.redit__state strong {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 500;
}

.redit__instances {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.redit__instances li {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
}

.redit__instances b {
  margin-left: auto;
  font-weight: 500;
  white-space: nowrap;
}

.redit__msg,
.redit__route {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.redit__msg p {
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  color: var(--color-ink-black);
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.redit__route div {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
}

.redit__muted {
  font-size: 12.5px;
  color: var(--color-ash-gray);
}

.redit__error {
  font-size: 12.5px;
  color: var(--status-crit);
}

.redit__refused {
  flex: 1;
  align-self: center;
}

.redit__chart.is-old {
  opacity: 0.55;
}

.redit__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

@media (max-width: 899.98px) {
  .redit__body {
    grid-template-columns: minmax(0, 1fr);
    overflow-y: auto;
  }

  .redit__form,
  .redit__preview {
    min-height: auto;
    overflow: visible;
  }

  .redit__preview {
    border-left: 0;
    border-top: 1px solid var(--border-hairline);
  }

  .redit__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
