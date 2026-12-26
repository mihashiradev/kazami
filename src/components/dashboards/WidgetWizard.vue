<script setup>
import { computed, ref, shallowRef, watch } from 'vue'
import { ArrowLeft, ArrowRight, Check, Plus, Trash2, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiStepper from '@/components/ui/UiStepper.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import PromqlEditor from '@/components/metrics/PromqlEditor.vue'
import CountEditor from '@/components/logs/CountEditor.vue'
import WidgetBody from './WidgetBody.vue'
import OptionSelect from './OptionSelect.vue'
import { EXAMPLES, presetQuery } from '@backend/dashboards'
import { useProjects } from '@backend/projects'
import { choiceOf, freshCount } from '@/lib/dashboards/counts'
import { DASH_COLORS, uid } from '@/lib/dashboards/look'
import { LEVEL_LABEL, TYPES as LOG_TYPES } from '@/lib/logFields'
import {
  PRESETS,
  REDUCERS,
  SPLITS,
  UNITS,
  WIDGET_TYPES,
  autoTitle,
  byLabel,
  defaultOptions,
  freshWidget,
  presetById,
  typeInfo,
} from '@/lib/dashboards/widgets'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// Widget wizard: type → data → appearance, with a live preview on the right.
// Data is a ready metric from the list (with filters and breakdown) or your own PromQL.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  widget: { type: Object, default: null }, // null means a new widget
  variables: { type: Array, default: () => [] },
  vars: { type: Object, default: () => ({}) },
})
const { projects } = useProjects()
const projectName = (id) => projects.value.find((p) => p.id === id)?.name ?? id
const emit = defineEmits(['save'])

const heading = computed(() => draft.value?.type === 'heading') // a heading has only text
const steps = computed(() => [t('dashboards.wiz.stepType'), t('dashboards.wiz.stepData'), t('dashboards.wiz.stepLook')].slice(0, heading.value ? 2 : 3))
const last = computed(() => steps.value.length - 1)
const step = ref(0)
const draft = ref(null)
const isNew = computed(() => !props.widget)

watch(open, (v) => {
  if (!v) return
  draft.value = props.widget ? JSON.parse(JSON.stringify(props.widget)) : freshWidget('timeseries', uid())
  step.value = props.widget ? 1 : 0
})

const info = computed(() => typeInfo(draft.value?.type))
const isMetrics = computed(() => info.value.data === 'metrics')

// ——— Step 1: type ———
function pickType(type) {
  const d = draft.value
  if (d.type === type) return
  const next = typeInfo(type)
  const keepData = isMetrics.value && next.data === 'metrics'
  const fresh = freshWidget(type, d.id)
  draft.value = {
    ...fresh,
    title: d.title,
    description: d.description,
    w: isNew.value || 'heading' === type || 'heading' === d.type ? next.w : d.w,
    h: isNew.value || 'heading' === type || 'heading' === d.type ? next.h : d.h,
    data: keepData ? d.data : fresh.data,
    // Units and thresholds survive a type change: they are usually set for the metric
    options: { ...defaultOptions(type), ...(keepData ? pick(d.options, ['unit', 'decimals', 'thresholds', 'reducer']) : {}) },
  }
}
const pick = (o, keys) => Object.fromEntries(keys.filter((k) => o?.[k] !== undefined).map((k) => [k, o[k]]))

// ——— Step 2: data ———
const preset = computed(() => draft.value.data.preset)
const presetGroups = computed(() => {
  const out = new Map()
  for (const p of PRESETS) {
    if (!out.has(p.group)) out.set(p.group, [])
    out.get(p.group).push(p)
  }
  return [...out.entries()]
})
const presetDef = computed(() => presetById(preset.value?.id))

function choosePreset(p) {
  const pr = draft.value.data.preset
  pr.id = p.id
  if (!p.by.includes(pr.by)) pr.by = p.by[0] ?? null
  if (!p.filters.includes('host')) pr.host = 'all'
  if (pr.split === 'by' && !p.by.length) pr.split = 'series'
  if (p.unit && draft.value.options.unit === 'auto') draft.value.options.unit = p.unit
}

const hostVars = computed(() => props.variables.filter((v) => v.source === 'host'))
/** What stands in the list before the hosts: "all" and the dashboard variables */
const beforeHosts = (all) => [{ value: all, label: t('dashboards.wiz.allHosts') }, ...hostVars.value.map((v) => ({ value: `$${v.name}`, label: t('dashboards.wiz.dashVar', { name: `$${v.name}` }) }))]
const projectOptions = computed(() => [{ value: 'all', label: t('dashboards.wiz.allProjects') }, ...projects.value.map((p) => ({ value: p.id, label: p.name }))])
const splitOptions = computed(() => SPLITS.filter((s) => s.value !== 'by' || presetDef.value.by.length))
const byOptions = computed(() => presetDef.value.by.map((l) => ({ value: l, label: byLabel(l) })))
const previewData = shallowRef(null)
const generated = computed(() => (draft.value?.data.mode === 'preset' ? presetQuery(draft.value, previewData.value) : ''))

function toPromql() {
  const d = draft.value.data
  d.queries = [{ expr: generated.value, legend: d.preset.legend ?? '' }]
  d.mode = 'promql'
}
function setMode(mode) {
  const d = draft.value.data
  if (mode === 'count') d.count ??= freshCount()
  if (mode === 'promql' && d.mode === 'preset' && !d.queries.some((q) => q.expr.trim())) return toPromql()
  d.mode = mode
}
const LETTERS = 'ABCDEFGHIJ'
const MOST_QUERIES = LETTERS.length
const addQuery = () => draft.value.data.queries.length < MOST_QUERIES && draft.value.data.queries.push({ expr: '', legend: '' })
const removeQuery = (i) => {
  draft.value.data.queries.splice(i, 1)
  if (!draft.value.data.queries.length) addQuery()
}

// Counting over logs: its lists are like the filters on the logs page
const countOne = (kind) => computed({
  get: () => draft.value.data.count[kind]?.[0] ?? 'all',
  set: (v) => (v === 'all' ? delete draft.value.data.count[kind] : (draft.value.data.count[kind] = [v])),
})
const countHost = countOne('host')
const countProject = countOne('project')
const countChoice = computed(() => choiceOf(draft.value, props.vars ?? {}) ?? {})
const countRest = computed(() => ['level', 'type', 'name'].flatMap((k) => (draft.value.data.count[k] ?? []).map((value) => ({ k, value }))))
function dropRest({ k, value }) {
  const { count } = draft.value.data
  count[k] = count[k].filter((v) => v !== value)
  if (!count[k].length) delete count[k]
}

// Logs
const logTypeOptions = [{ value: '', label: t('dashboards.wiz.allSources') }, ...LOG_TYPES.map((x) => ({ value: x.key, label: x.label }))]
function toggleLevel(l) {
  const set = new Set(draft.value.options.levels)
  set.has(l) ? set.delete(l) : set.add(l)
  draft.value.options.levels = ['error', 'warn', 'info', 'debug'].filter((x) => set.has(x))
}

// ——— Step 3: appearance ———
const WIDTHS = [
  { value: 3, label: '¼' },
  { value: 4, label: '⅓' },
  { value: 6, label: '½' },
  { value: 8, label: '⅔' },
  { value: 12, label: t('dashboards.wiz.widthFull') },
]
const HEIGHTS = [
  { value: 2, label: 'S' },
  { value: 3, label: 'M' },
  { value: 4, label: 'L' },
  { value: 6, label: 'XL' },
]
const STYLES = [
  { value: 'line', label: t('dashboards.wiz.style.line') },
  { value: 'area', label: t('dashboards.wiz.style.area') },
  { value: 'stacked', label: t('dashboards.wiz.style.stacked') },
  { value: 'bars', label: t('dashboards.wiz.style.bars') },
]
const DECIMALS = [
  { value: '', label: t('dashboards.unit.auto') },
  { value: 0, label: '0' },
  { value: 1, label: num(0, 1) },
  { value: 2, label: num(0, 2) },
  { value: 3, label: num(0, 3) },
]
const has = (key) => draft.value && key in draft.value.options

// ——— Preview and saving ———
const previewWidget = computed(() => (draft.value ? { ...draft.value, title: draft.value.title || autoTitle(draft.value, projectName) } : null))
const previewH = computed(() => Math.min(380, draft.value.h * 84 - 12))
const canNext = computed(() => {
  if (step.value !== 1 || !isMetrics.value) return true
  const d = draft.value.data
  if (d.mode === 'count') return !!choiceOf(draft.value, {})
  return d.mode === 'preset' || d.queries.some((q) => q.expr.trim())
})

function save() {
  const w = draft.value
  if (w.data.mode !== 'count') delete w.data.count
  if (w.data.mode === 'promql') w.data.queries = w.data.queries.filter((q) => q.expr.trim())
  emit('save', { ...w, title: w.title.trim() || autoTitle(w, projectName) })
  open.value = false
}
</script>

<template>
  <UiModal v-model:open="open" :width="1080" :max-height="820" :label="t('dashboards.wiz.configure')">
    <div v-if="draft" class="wiz">
      <header class="wiz__head">
        <h2>{{ isNew ? t('dashboards.wiz.new') : t('dashboards.wiz.configure') }}</h2>
        <UiStepper class="wiz__stepper" :steps="steps" :current="step" />
        <button type="button" class="wiz__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="wiz__body">
        <!-- ——— Settings ——— -->
        <div class="wiz__form">
          <!-- Step 1 -->
          <section v-if="step === 0" class="wiz__types">
            <button
              v-for="tp in WIDGET_TYPES"
              :key="tp.type"
              type="button"
              class="wiz__type"
              :class="{ 'is-on': draft.type === tp.type }"
              @click="pickType(tp.type)"
              @dblclick="(pickType(tp.type), (step = 1))"
            >
              <component :is="tp.icon" :size="18" />
              <b>{{ tp.label }}</b>
              <span>{{ tp.desc }}</span>
              <Check v-if="draft.type === tp.type" :size="14" class="wiz__check" />
            </button>
          </section>

          <!-- Step 2: metrics -->
          <section v-else-if="step === 1 && isMetrics" class="wiz__section">
            <UiSegmented
              :model-value="draft.data.mode"
              :options="[
                { value: 'preset', label: t('dashboards.wiz.preset') },
                { value: 'promql', label: 'PromQL' },
                { value: 'count', label: t('dashboards.wiz.count') },
              ]"
              size="sm"
              :label="t('dashboards.wiz.dataSource')"
              @update:model-value="setMode"
            />

            <template v-if="draft.data.mode === 'preset'">
              <div class="wiz__presets">
                <div v-for="[group, items] in presetGroups" :key="group" class="wiz__pgroup">
                  <h4>{{ group }}</h4>
                  <button
                    v-for="p in items"
                    :key="p.id"
                    type="button"
                    class="wiz__preset"
                    :class="{ 'is-on': preset.id === p.id }"
                    @click="choosePreset(p)"
                  >
                    {{ p.title }}
                  </button>
                </div>
              </div>

              <div class="wiz__grid2">
                <label v-if="presetDef.filters.includes('project')" class="f">
                  <span>{{ t('dashboards.wiz.project') }}</span>
                  <UiSelect v-model="preset.project" :options="projectOptions" />
                </label>
                <label v-if="presetDef.filters.includes('host')" class="f">
                  <span>{{ t('dashboards.wiz.host') }}</span>
                  <OptionSelect v-model="preset.host" kind="host" :before="beforeHosts('all')" />
                </label>
                <label v-if="!presetDef.fixedBy" class="f">
                  <span>{{ t('dashboards.wiz.split') }}</span>
                  <UiSelect v-model="preset.split" :options="splitOptions" />
                </label>
                <label v-if="preset.split === 'by' && !presetDef.fixedBy" class="f">
                  <span>{{ t('dashboards.wiz.label') }}</span>
                  <UiSelect v-model="preset.by" :options="byOptions" />
                </label>
                <label class="f">
                  <span>{{ t('dashboards.wiz.legend') }}</span>
                  <input v-model="preset.legend" class="input mono" :placeholder="t('dashboards.wiz.legendPh', { ex: '{{host}}' })" spellcheck="false" />
                </label>
              </div>

              <div class="wiz__code">
                <span>PromQL</span>
                <code>{{ generated }}</code>
                <button type="button" :disabled="!generated" @click="toPromql">{{ t('dashboards.wiz.editAsPromql') }}</button>
              </div>
            </template>

            <template v-else-if="draft.data.mode === 'count'">
              <CountEditor v-model="draft.data.count.query" :choice="{ ...countChoice, query: undefined }" :every="draft.type === 'timeseries'" />
              <p class="wiz__hint">
                {{ t('dashboards.wiz.countHint') }}
                <template v-if="hostVars.length">{{ t('dashboards.wiz.countVars') }} <code>host:${{ hostVars[0].name }}</code></template>
              </p>
              <div class="wiz__grid2">
                <label class="f">
                  <span>{{ t('dashboards.wiz.project') }}</span>
                  <UiSelect v-model="countProject" :options="projectOptions" />
                </label>
                <label class="f">
                  <span>{{ t('dashboards.wiz.host') }}</span>
                  <OptionSelect v-model="countHost" kind="host" :before="beforeHosts('all')" />
                </label>
              </div>
              <div v-if="countRest.length" class="wiz__rest">
                <button v-for="r in countRest" :key="r.k + r.value" type="button" :aria-label="t('ui.removeTag', { tag: r.value })" @click="dropRest(r)">{{ r.k }}: {{ r.value }}<X :size="12" /></button>
              </div>
            </template>

            <template v-else>
              <div v-for="(q, i) in draft.data.queries" :key="i" class="wiz__query">
                <span class="wiz__letter">{{ LETTERS[i] }}</span>
                <div class="wiz__qbody">
                  <PromqlEditor v-model="q.expr" />
                  <input v-model="q.legend" class="input mono sm" :placeholder="t('dashboards.wiz.queryLegendPh', { ex: '{{host}} · {{container}}' })" spellcheck="false" />
                </div>
                <button type="button" class="wiz__icon" :aria-label="t('metrics.query.remove')" @click="removeQuery(i)"><Trash2 :size="15" /></button>
              </div>
              <div class="wiz__row">
                <UiButton size="sm" variant="ghost" :disabled="draft.data.queries.length >= MOST_QUERIES" @click="addQuery"><Plus />{{ t('metrics.query.add') }}</UiButton>
                <span v-if="variables.length" class="wiz__hint">
                  {{ t('dashboards.wiz.dashVars') }} <code v-for="v in variables" :key="v.name">${{ v.name }}</code> {{ t('dashboards.wiz.dashVarsWrite') }} <code>host=~"$host"</code>
                </span>
              </div>
              <div class="wiz__examples">
                <span>{{ t('metrics.examplesLabel') }}</span>
                <button v-for="e in EXAMPLES" :key="e" type="button" @click="draft.data.queries[draft.data.queries.length - 1].expr = e">
                  <code>{{ e }}</code>
                </button>
              </div>
            </template>
          </section>

          <!-- Step 2: alerts -->
          <section v-else-if="step === 1 && draft.type === 'alerts'" class="wiz__section">
            <label class="f">
              <span>{{ t('dashboards.wiz.whichAlerts') }}</span>
              <UiSegmented
                v-model="draft.options.state"
                :options="[
                  { value: 'all', label: t('common.all') },
                  { value: 'firing', label: t('dashboards.wiz.firing') },
                  { value: 'pending', label: t('dashboards.wiz.pending') },
                ]"
                size="sm"
                :label="t('dashboards.wiz.state')"
              />
            </label>
            <label class="f">
              <span>{{ t('dashboards.wiz.project') }}</span>
              <UiSelect v-model="draft.options.project" :options="projectOptions" />
            </label>
          </section>

          <!-- Step 2: logs -->
          <section v-else-if="step === 1 && draft.type === 'logs'" class="wiz__section">
            <div class="f">
              <span>{{ t('dashboards.wiz.levels') }}</span>
              <div class="wiz__chips">
                <button
                  v-for="l in ['error', 'warn', 'info', 'debug']"
                  :key="l"
                  type="button"
                  :class="[`is-${l}`, { 'is-on': draft.options.levels.includes(l) }]"
                  @click="toggleLevel(l)"
                >
                  {{ LEVEL_LABEL[l] }}
                </button>
              </div>
            </div>
            <div class="wiz__grid2">
              <label class="f">
                <span>{{ t('dashboards.wiz.host') }}</span>
                <OptionSelect v-model="draft.options.host" kind="host" :before="beforeHosts('')" />
              </label>
              <label class="f">
                <span>{{ t('dashboards.wiz.source') }}</span>
                <UiSelect v-model="draft.options.type" :options="logTypeOptions" />
              </label>
              <label class="f">
                <span>{{ t('dashboards.wiz.textContains') }}</span>
                <input v-model="draft.options.text" class="input" :placeholder="t('dashboards.wiz.textPh')" />
              </label>
              <label class="f">
                <span>{{ t('dashboards.wiz.lines') }}</span>
                <UiSelect v-model="draft.options.limit" :options="[20, 50, 100, 200]" />
              </label>
            </div>
          </section>

          <!-- Step 2: text -->
          <section v-else-if="step === 1 && draft.type === 'text'" class="wiz__section">
            <label class="f">
              <span>{{ t('dashboards.wiz.noteText') }}</span>
              <textarea v-model="draft.options.text" class="input area" rows="10" spellcheck="true" />
            </label>
            <p class="wiz__hint">{{ t('dashboards.wiz.markupHint') }}</p>
          </section>

          <!-- Step 2: heading -->
          <section v-else-if="step === 1 && heading" class="wiz__section">
            <label class="f">
              <span>{{ t('dashboards.wiz.title') }}</span>
              <input v-model="draft.title" class="input" maxlength="120" :placeholder="autoTitle(draft, projectName)" />
            </label>
          </section>

          <!-- Step 3 -->
          <section v-else-if="step === 2" class="wiz__section">
            <div class="wiz__grid2">
              <label class="f is-wide">
                <span>{{ t('dashboards.wiz.title') }}</span>
                <input v-model="draft.title" class="input" :placeholder="autoTitle(draft, projectName)" />
              </label>
              <label class="f is-wide">
                <span>{{ t('dashboards.wiz.description') }} <small>{{ t('dashboards.wiz.descriptionHint') }}</small></span>
                <input v-model="draft.description" class="input" :placeholder="t('dashboards.wiz.descriptionPh')" />
              </label>
              <div class="f">
                <span>{{ t('dashboards.wiz.width') }}</span>
                <UiSegmented v-model="draft.w" :options="WIDTHS" size="sm" :label="t('dashboards.wiz.width')" />
              </div>
              <div class="f">
                <span>{{ t('dashboards.wiz.height') }}</span>
                <UiSegmented v-model="draft.h" :options="HEIGHTS" size="sm" :label="t('dashboards.wiz.height')" />
              </div>
            </div>

            <template v-if="isMetrics">
              <h4 class="wiz__sub">{{ info.label }}</h4>
              <div class="wiz__grid2">
                <div v-if="has('style')" class="f is-wide">
                  <span>{{ t('dashboards.wiz.styleLabel') }}</span>
                  <UiSegmented v-model="draft.options.style" :options="STYLES" size="sm" :label="t('dashboards.wiz.styleLabel')" />
                </div>
                <label v-if="has('reducer')" class="f">
                  <span>{{ t('dashboards.wiz.value') }}</span>
                  <UiSelect v-model="draft.options.reducer" :options="REDUCERS" />
                </label>
                <label class="f">
                  <span>{{ t('dashboards.wiz.units') }}</span>
                  <UiSelect v-model="draft.options.unit" :options="UNITS" />
                </label>
                <label class="f">
                  <span>{{ t('dashboards.wiz.decimals') }}</span>
                  <UiSelect v-model="draft.options.decimals" :options="DECIMALS" />
                </label>
                <label v-if="has('limit')" class="f">
                  <span>{{ t('dashboards.wiz.seriesLimit') }}</span>
                  <UiSelect v-model="draft.options.limit" :options="[5, 8, 10, 20, 50]" />
                </label>
                <label v-if="has('sort')" class="f">
                  <span>{{ t('dashboards.wiz.order') }}</span>
                  <UiSelect
                    v-model="draft.options.sort"
                    :options="[
                      { value: 'desc', label: t('dashboards.wiz.largestFirst') },
                      { value: 'asc', label: t('dashboards.wiz.smallestFirst') },
                    ]"
                  />
                </label>
                <template v-if="has('min')">
                  <label class="f">
                    <span>{{ t('dashboards.wiz.scaleMin') }}</span>
                    <input v-model="draft.options.min" type="number" class="input" placeholder="0" />
                  </label>
                  <label class="f">
                    <span>{{ t('dashboards.wiz.scaleMax') }}</span>
                    <input v-model="draft.options.max" type="number" class="input" :placeholder="t('dashboards.wiz.auto')" />
                  </label>
                </template>
                <div v-if="has('legend')" class="f">
                  <span>{{ t('dashboards.wiz.legendToggle') }}</span>
                  <button type="button" class="switch" :aria-pressed="draft.options.legend" @click="draft.options.legend = !draft.options.legend">
                    <i />{{ draft.options.legend ? t('dashboards.wiz.shown') : t('dashboards.wiz.hiddenF') }}
                  </button>
                </div>
                <div v-if="has('sparkline')" class="f">
                  <span>{{ draft.type === 'table' ? t('dashboards.wiz.sparkline') : t('dashboards.w.trend') }}</span>
                  <button type="button" class="switch" :aria-pressed="draft.options.sparkline" @click="draft.options.sparkline = !draft.options.sparkline">
                    <i />{{ draft.options.sparkline ? t('dashboards.wiz.shown') : t('dashboards.wiz.hiddenM') }}
                  </button>
                </div>
              </div>

              <template v-if="has('thresholds')">
                <h4 class="wiz__sub">{{ t('dashboards.wiz.thresholds') }} <small>{{ t('dashboards.wiz.thresholdsHint') }}</small></h4>
                <div class="wiz__grid3">
                  <label class="f">
                    <span class="is-warn">{{ t('dashboards.wiz.warn') }}</span>
                    <input v-model="draft.options.thresholds.warn" type="number" class="input" placeholder="—" />
                  </label>
                  <label class="f">
                    <span class="is-crit">{{ t('dashboards.wiz.crit') }}</span>
                    <input v-model="draft.options.thresholds.crit" type="number" class="input" placeholder="—" />
                  </label>
                  <label class="f">
                    <span>{{ t('dashboards.wiz.badWhen') }}</span>
                    <UiSelect
                      v-model="draft.options.thresholds.mode"
                      :options="[
                        { value: 'above', label: t('dashboards.wiz.above') },
                        { value: 'below', label: t('dashboards.wiz.below') },
                      ]"
                    />
                  </label>
                </div>
              </template>

              <template v-if="has('color')">
                <h4 class="wiz__sub">{{ t('dashboards.form.color') }} <small>{{ has('thresholds') ? t('dashboards.wiz.colorNoThr') : t('dashboards.wiz.colorAll') }}</small></h4>
                <div class="wiz__colors">
                  <button type="button" class="is-palette" :class="{ 'is-on': !draft.options.color }" :title="t('dashboards.wiz.palette')" @click="draft.options.color = null">
                    <i v-for="c in DASH_COLORS.slice(1, 5)" :key="c.key" :style="{ background: c.value }" />
                  </button>
                  <button
                    v-for="c in DASH_COLORS"
                    :key="c.key"
                    type="button"
                    :class="{ 'is-on': draft.options.color === c.value }"
                    :title="c.label"
                    :style="{ background: c.value }"
                    @click="draft.options.color = c.value"
                  />
                </div>
              </template>
            </template>
          </section>
        </div>

        <!-- ——— Preview ——— -->
        <aside class="wiz__preview">
          <div class="wiz__preview-head">
            <span>{{ t('dashboards.wiz.preview') }}</span>
            <small class="tnum">{{ t('dashboards.wiz.previewSize', { w: draft.w, h: HEIGHTS.find((h) => h.value === draft.h)?.label ?? draft.h }) }}</small>
          </div>
          <div class="wiz__card" :style="{ height: `${previewH}px` }">
            <h3>{{ previewWidget.title }}</h3>
            <WidgetBody :key="`${draft.type}:${draft.h}`" class="wiz__card-body" :widget="previewWidget" :vars="vars" @data="previewData = $event" />
          </div>
          <p v-if="vars && Object.keys(vars).length" class="wiz__hint">
            {{ t('dashboards.wiz.previewVars') }} <template v-for="(v, k) in vars" :key="k"><code>${{ k }}</code> = {{ v === 'all' ? t('dashboards.wiz.allLower') : v }} </template>
          </p>
        </aside>
      </div>

      <footer class="wiz__foot">
        <UiButton v-if="step > 0" variant="ghost" @click="step--"><ArrowLeft />{{ t('common.back') }}</UiButton>
        <span class="wiz__spacer" />
        <UiButton v-if="!isNew && step < last" variant="ghost" @click="save">{{ t('common.save') }}</UiButton>
        <UiButton v-if="step < last" variant="primary" :disabled="!canNext" @click="step++">{{ t('common.next') }}<ArrowRight /></UiButton>
        <UiButton v-else variant="primary" @click="save"><Check />{{ isNew ? t('dashboards.wiz.addToDashboard') : t('common.save') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.wiz__rest {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.wiz__rest button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 26px;
  padding: 0 10px;
  border-radius: 9999px;
  font-size: 12px;
  background: var(--surface-card-mist);
}

.wiz__rest button:hover {
  background: var(--active-bg);
}

.wiz {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: min(820px, calc(100dvh - 120px));
}

.wiz__head {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 24px;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.wiz__head h2 {
  font-size: 17px;
  font-weight: 500;
  white-space: nowrap;
}

.wiz__stepper {
  max-width: 420px;
  width: 100%;
  justify-self: center;
}

.wiz__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.wiz__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.wiz__body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 420px;
  min-height: 0;
  flex: 1;
  overflow: hidden;
}

.wiz__form {
  min-height: 0;
  overflow-y: auto;
  padding: 20px 24px 28px;
}

.wiz__preview {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 0;
  overflow-y: auto;
  padding: 20px;
  border-left: 1px solid var(--border-hairline);
  background: var(--color-fog-white);
}

.wiz__preview-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.wiz__card {
  --w-bg: var(--color-paper-white);
  --surface-card-mist: var(--color-paper-white);
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 14px;
  border: 1px solid var(--border-hairline);
  border-radius: var(--radius-card);
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle);
}

.wiz__card h3 {
  margin: 0;
  font-size: 13.5px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.wiz__card-body {
  flex: 1;
}

.wiz__foot {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

.wiz__spacer {
  flex: 1;
}

/* ——— Type ——— */
.wiz__types {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 10px;
}

.wiz__type {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 14px;
  border: 1px solid var(--border-hairline);
  border-radius: 14px;
  text-align: left;
  transition: border-color 0.15s, background 0.15s, box-shadow 0.15s;
}

.wiz__type:hover {
  background: var(--color-fog-white);
}

.wiz__type.is-on {
  border-color: var(--color-ink-black);
  box-shadow: inset 0 0 0 1px var(--color-ink-black);
}

.wiz__type svg:first-child {
  color: var(--series-1);
}

.wiz__type b {
  font-size: 13.5px;
  font-weight: 500;
}

.wiz__type span {
  font-size: 12px;
  line-height: 1.4;
  color: var(--color-slate-gray);
}

.wiz__check {
  position: absolute;
  top: 12px;
  right: 12px;
}

/* ——— Fields ——— */
.wiz__section {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.wiz__grid2,
.wiz__grid3 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px 16px;
}

.wiz__grid3 {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.f {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.f.is-wide {
  grid-column: 1 / -1;
}

.f > span {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.f small,
.wiz__sub small {
  font-weight: 400;
  color: var(--color-ash-gray);
}

.f .is-warn {
  color: var(--status-warn);
}

.f .is-crit {
  color: var(--status-crit);
}

.input {
  width: 100%;
  height: 34px;
  padding: 0 12px;
  border: 0;
  border-radius: 10px;
  outline: none;
  font: inherit;
  font-size: 13px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s;
}

.input:focus {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.input.sm {
  height: 30px;
  font-size: 12px;
}

.input.area {
  height: auto;
  padding: 10px 12px;
  line-height: 1.5;
  resize: vertical;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
}

.mono {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
}

.wiz__sub {
  margin: 8px 0 -4px;
  font-size: 13px;
  font-weight: 500;
}

/* Ready metrics */
.wiz__presets {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}

.wiz__pgroup h4 {
  margin: 0 0 4px;
  font-size: 11.5px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.wiz__preset {
  display: block;
  width: 100%;
  padding: 6px 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
  transition: background 0.12s;
}

.wiz__preset:hover {
  background: var(--hover-bg);
}

.wiz__preset.is-on {
  font-weight: 500;
  background: var(--active-bg);
}

.wiz__code {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  padding: 10px 12px;
  border-radius: 10px;
  font-size: 12px;
  background: var(--color-fog-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.wiz__code > span {
  color: var(--color-ash-gray);
}

.wiz__code code {
  flex: 1 1 260px;
  min-width: 0;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  word-break: break-all;
  color: var(--blue-accent);
}

.wiz__code button {
  color: var(--color-slate-gray);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.wiz__code button:hover {
  color: var(--color-ink-black);
}

/* PromQL */
.wiz__query {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.wiz__letter {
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

.wiz__qbody {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1;
  min-width: 0;
}

.wiz__icon {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  margin-top: 5px;
  border-radius: 8px;
  color: var(--color-ash-gray);
}

.wiz__icon:hover {
  color: var(--status-crit);
  background: var(--hover-bg);
}

.wiz__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.wiz__hint {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.wiz__hint code,
.wiz__examples code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 11.5px;
}

.wiz__hint code {
  margin: 0 2px;
  color: var(--color-ink-soft);
}

.wiz__examples {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.wiz__examples button {
  padding: 4px 8px;
  border-radius: 8px;
  color: var(--color-ink-soft);
  background: var(--surface-card-mist);
}

.wiz__examples button:hover {
  background: var(--active-bg);
}

/* Log levels */
.wiz__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.wiz__chips button {
  height: 28px;
  padding: 0 12px;
  border-radius: 9999px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.wiz__chips button.is-on {
  color: var(--color-ink-black);
  background: var(--active-bg);
  box-shadow: none;
}

.wiz__chips button.is-on.is-error {
  color: var(--crit-text);
  background: rgb(204 74 54 / 0.12);
}

.wiz__chips button.is-on.is-warn {
  color: var(--warn-text);
  background: rgb(212 137 42 / 0.15);
}

/* Toggle */
.switch {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.switch i {
  position: relative;
  width: 32px;
  height: 18px;
  border-radius: 9999px;
  background: var(--line-strong);
  transition: background 0.2s;
}

.switch i::after {
  content: '';
  position: absolute;
  top: 2px;
  left: 2px;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: var(--knob);
  transition: transform 0.2s var(--ease-out);
}

.switch[aria-pressed='true'] {
  color: var(--color-ink-black);
}

.switch[aria-pressed='true'] i {
  --knob: var(--color-paper-white);
  background: var(--color-ink-black);
}

.switch[aria-pressed='true'] i::after {
  transform: translateX(14px);
}

/* Colors */
.wiz__colors {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.wiz__colors button {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  box-shadow: 0 0 0 2px var(--color-paper-white);
  transition: box-shadow 0.15s, transform 0.15s;
}

.wiz__colors button.is-on {
  box-shadow: 0 0 0 2px var(--color-paper-white), 0 0 0 4px var(--color-ink-black);
}

.wiz__colors .is-palette {
  display: grid;
  grid-template-columns: 1fr 1fr;
  overflow: hidden;
  background: none;
}

@media (max-width: 899.98px) {
  .wiz__body {
    grid-template-columns: minmax(0, 1fr);
    overflow-y: auto;
  }

  .wiz__form,
  .wiz__preview {
    min-height: auto;
    overflow: visible;
  }

  .wiz__preview {
    border-left: 0;
    border-top: 1px solid var(--border-hairline);
  }

  .wiz__head {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .wiz__stepper {
    grid-column: 1 / -1;
    grid-row: 2;
  }

  .wiz__presets,
  .wiz__grid2,
  .wiz__grid3 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
