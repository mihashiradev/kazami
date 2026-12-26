<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { ArrowLeft, Check, FileUp, LayoutDashboard, X } from 'lucide-vue-next'
import DashboardPreview from './DashboardPreview.vue'
import GrafanaReport from './GrafanaReport.vue'
import MissingMetrics from './MissingMetrics.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useProjects } from '@backend/projects'
import { FILE_MAX, readDashboards } from '@/lib/dashboards/file'
import { DASH_ICONS, colorValue } from '@/lib/dashboards/look'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

// Import dashboards from a file: choose it, drag it onto the page or paste the text → see
// how it looks on your own data and what is missing here → save. Nothing is created until the last button:
// all that you see is the hub's answer to a trial import.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  scopes: { type: Array, required: true }, // where one can be created: null means a shared one
  send: { type: Function, required: true },
  sample: { type: Function, default: null }, // a sample Grafana file, only in the demo
})
const emit = defineEmits(['done'])
const { projects } = useProjects()
const projectName = (id) => projects.value.find((p) => p.id === id)?.name ?? id

const text = ref('')
const error = ref('')
const busy = ref(false)
const answer = ref(null) // null means no file is chosen yet
const at = ref(0) // which dashboard of the file is shown
const names = reactive({}) // { host: { 'db-01': 'pg-1' | 'all' | '' } }, empty means keep as is
const to = ref([])
let file = null
let round = 0

function reset() {
  round++
  file = null
  answer.value = null
  text.value = error.value = ''
  busy.value = false
  at.value = 0
  to.value = []
  for (const k of Object.keys(names)) delete names[k]
}
function start() {
  reset()
  open.value = true
}

// ——— File ———
function load(raw) {
  const found = readDashboards(raw)
  if (!found) return void (error.value = t('dashboards.transfer.notJson'))
  file = found
  to.value = (Array.isArray(found.dashboards) ? found.dashboards : []).map(() => ({}))
  ask()
}
async function take(f) {
  if (!f) return
  if (f.size > FILE_MAX) return void (error.value = t('dashboards.transfer.tooBig'))
  load(await f.text())
}
function choose(e) {
  const [f] = e.target.files
  e.target.value = '' // the same file can be chosen again after editing
  take(f)
}

// The file is dropped onto the page; no window has to be opened for this
const over = ref(false)
let depth = 0
const hasFile = (e) => props.scopes.length && [...(e.dataTransfer?.types ?? [])].includes('Files')
const enter = (e) => hasFile(e) && (e.preventDefault(), depth++, (over.value = true))
const leave = (e) => hasFile(e) && --depth <= 0 && ((depth = 0), (over.value = false))
const hover = (e) => hasFile(e) && e.preventDefault()
function drop(e) {
  if (!hasFile(e)) return
  e.preventDefault()
  depth = 0
  over.value = false
  start()
  take(e.dataTransfer.files[0])
}
const LISTENERS = { dragenter: enter, dragleave: leave, dragover: hover, drop }
onMounted(() => Object.entries(LISTENERS).forEach(([k, f]) => window.addEventListener(k, f)))
onBeforeUnmount(() => Object.entries(LISTENERS).forEach(([k, f]) => window.removeEventListener(k, f)))

// ——— Check on the hub ———
const chosen = () => Object.fromEntries(Object.entries(names).map(([kind, list]) => [kind, Object.fromEntries(Object.entries(list).filter(([, v]) => v))]))
/** What is missing here: at first we show everything, so data is visible rather than empty widgets */
function suggest(missing) {
  let fresh = false
  for (const { kind, name } of missing) {
    if (kind === 'metric' || name in (names[kind] ?? {})) continue
    ;(names[kind] ??= {})[name] = 'all'
    fresh = true
  }
  return fresh
}
async function ask() {
  const mine = ++round
  busy.value = true
  error.value = ''
  try {
    let res = await props.send({ file, names: chosen(), to: to.value, dryRun: true })
    if (mine === round && suggest(res.missing)) res = await props.send({ file, names: chosen(), to: to.value, dryRun: true })
    if (mine !== round) return
    answer.value = res
    // Only the hub knows how many dashboards a Grafana file will give
    if (to.value.length !== res.dashboards.length) to.value = res.dashboards.map((_, i) => to.value[i] ?? {})
  } catch (e) {
    if (mine === round) error.value = e.text ?? String(e)
  } finally {
    if (mine === round) busy.value = false
  }
}
async function save() {
  if (busy.value) return
  const mine = ++round
  busy.value = true
  error.value = ''
  try {
    // We replace the version that was shown: if the dashboard has been changed since, the hub refuses
    const places = to.value.map((p, i) => (p.replace && p.replace === list.value[i].same?.id ? { ...p, version: list.value[i].same.version } : p))
    const res = await props.send({ file, names: chosen(), to: places, dryRun: false })
    if (mine !== round) return
    open.value = false
    emit('done', res.dashboards.map((d) => d.id).filter(Boolean))
  } catch (e) {
    if (mine !== round) return
    // The dashboard to be replaced was changed meanwhile, so we show what it is now
    if (e.status === 412) await ask()
    error.value = e.status === 412 ? t('dashboards.transfer.stale') : (e.text ?? String(e))
  } finally {
    if (mine === round) busy.value = false
  }
}

// ——— What to show ———
const list = computed(() => answer.value?.dashboards ?? [])
const now = computed(() => list.value[at.value])
const place = computed(() => to.value[at.value] ?? {})
const picked = computed(() => to.value.filter((p) => !p.skip).length)
// Possibly nothing was carried over from a Grafana dashboard
const nothing = computed(() => list.value.every((d) => d.grafana && !d.widgets.length))
function set(i, fields) {
  to.value = to.value.map((p, k) => (k === i ? Object.fromEntries(Object.entries({ ...p, ...fields }).filter(([, v]) => v !== undefined)) : p))
  ask()
}
const replacing = computed(() => !!place.value.replace)
const setReplace = (on) => set(at.value, { replace: on ? now.value.same.id : undefined })
const scopeOptions = computed(() => props.scopes.map((s) => ({ ...s, value: s.value ?? '' })))
const placeName = (project) => (project ? projectName(project) : t('dashboards.form.everyone'))

const foreign = computed(() => (answer.value?.missing ?? []).filter((m) => m.kind !== 'metric'))
const metrics = computed(() => (answer.value?.missing ?? []).filter((m) => m.kind === 'metric').map((m) => m.name))
const options = (m) => [
  { value: 'all', label: t(`dashboards.transfer.all.${m.kind}`) },
  ...(answer.value.known[m.kind] ?? []).map((v) => ({ value: v, label: m.kind === 'project' ? projectName(v) : v })),
  { value: '', label: t('dashboards.transfer.keep') },
]
function answerTo(m, v) {
  ;(names[m.kind] ??= {})[m.name] = v
  ask()
}
const where = (m) => (m.widgets ? t('dashboards.transfer.inWidgets', m.widgets) : t('dashboards.transfer.outside'))
const ago = (v) => timeAgo(Math.round((Date.now() - new Date(v).getTime()) / 60000))

defineExpose({ start })
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div v-if="over" class="idrop">
        <span><FileUp :size="22" />{{ t('dashboards.transfer.dropHere') }}</span>
      </div>
    </Transition>
  </Teleport>

  <!-- ——— Where from ——— -->
  <UiModal v-if="!answer" v-model:open="open" :width="620" :label="t('dashboards.transfer.title')">
    <form class="imp" @submit.prevent="load(text)">
      <header class="imp__head">
        <h2>{{ t('dashboards.transfer.title') }}</h2>
        <button type="button" class="imp__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>
      <div class="imp__pick">
        <label class="imp__file">
          <input type="file" accept=".json,application/json" @change="choose" />
          <FileUp :size="20" />
          <b>{{ t('dashboards.transfer.choose') }}</b>
          <small>{{ t('dashboards.transfer.chooseHint') }}</small>
        </label>
        <label class="f">
          <span>{{ t('dashboards.transfer.paste') }}</span>
          <textarea v-model="text" rows="6" spellcheck="false" placeholder="{ &quot;kazami&quot;: &quot;dashboards&quot;, … }" @input="error = ''" />
        </label>
      </div>
      <footer class="imp__foot">
        <UiButton v-if="sample && !error" class="imp__sample" variant="ghost" @click="load(sample())">{{ t('dashboards.transfer.sample') }}</UiButton>
        <p v-if="error" class="imp__error" role="alert">{{ error }}</p>
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" type="submit" :disabled="!text.trim() || busy">{{ t('common.next') }}</UiButton>
      </footer>
    </form>
  </UiModal>

  <!-- ——— What you get ——— -->
  <UiModal v-else v-model:open="open" :width="1180" :max-height="860" :label="t('dashboards.transfer.title')">
    <div class="imp imp--check">
      <header class="imp__head">
        <h2>{{ t('dashboards.transfer.title') }}</h2>
        <button type="button" class="imp__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="imp__body">
        <div class="imp__form">
          <section v-if="list.length > 1">
            <h3>{{ t('dashboards.transfer.inFile', list.length) }}</h3>
            <ul class="imp__list">
              <li v-for="(d, i) in list" :key="i" :class="{ 'is-on': i === at, 'is-off': to[i]?.skip }">
                <input type="checkbox" :checked="!to[i]?.skip" :aria-label="d.title" @change="set(i, { skip: $event.target.checked ? undefined : true })" />
                <button type="button" @click="at = i">
                  <span>{{ d.title }}</span>
                  <small v-if="to[i]?.replace">{{ t('dashboards.transfer.willReplace') }}</small>
                  <small v-else-if="d.same">{{ t('dashboards.transfer.exists') }}</small>
                </button>
              </li>
            </ul>
          </section>

          <section v-if="!place.skip && !nothing">
            <h3>{{ list.length > 1 ? now.title : t('dashboards.transfer.where') }}</h3>
            <template v-if="now.same">
              <UiSegmented
                :model-value="replacing ? 'replace' : 'new'"
                :options="[
                  { value: 'new', label: t('dashboards.transfer.asNew') },
                  { value: 'replace', label: t('dashboards.transfer.replace') },
                ]"
                size="sm"
                :label="t('dashboards.transfer.where')"
                @update:model-value="setReplace($event === 'replace')"
              />
              <p class="imp__hint">
                {{ replacing ? t('dashboards.transfer.replaceHint', { place: placeName(now.same.project) }) : t('dashboards.transfer.sameHint', { ago: ago(now.same.updatedAt) }) }}
              </p>
            </template>
            <label v-if="!replacing" class="f">
              <span>{{ t('dashboards.transfer.whoSees') }}</span>
              <UiSelect :model-value="now.project ?? ''" :options="scopeOptions" @update:model-value="set(at, { project: $event })" />
            </label>
          </section>

          <GrafanaReport v-if="now.grafana && !place.skip" :report="now.grafana" />

          <section v-if="foreign.length">
            <h3>{{ t('dashboards.transfer.missing') }}</h3>
            <p class="imp__hint">{{ t('dashboards.transfer.missingHint') }}</p>
            <ul class="imp__names">
              <li v-for="m in foreign" :key="m.kind + m.name">
                <span class="imp__name">
                  <b :title="m.name">{{ m.name }}</b>
                  <small>{{ t(`dashboards.transfer.kind.${m.kind}`) }} · {{ where(m) }}</small>
                </span>
                <UiSelect size="sm" :model-value="names[m.kind]?.[m.name] ?? ''" :options="options(m)" :aria-label="m.name" @update:model-value="answerTo(m, $event)" />
              </li>
            </ul>
          </section>

          <section v-if="metrics.length">
            <h3>{{ t('dashboards.transfer.metrics') }}</h3>
            <p class="imp__hint">{{ t('dashboards.transfer.metricsHint') }}</p>
            <MissingMetrics :names="metrics" />
          </section>

          <p v-if="!foreign.length && !metrics.length && picked && !nothing" class="imp__ok"><Check :size="15" />{{ t('dashboards.transfer.allHere') }}</p>
        </div>

        <aside class="imp__preview" :class="{ 'is-off': place.skip }">
          <header>
            <span class="imp__badge" :style="{ background: colorValue(now.color) }"><component :is="DASH_ICONS[now.icon] ?? LayoutDashboard" :size="17" /></span>
            <div>
              <h3>{{ now.title }}</h3>
              <p>{{ now.description || t('dashboards.list.widgets', now.widgets.length) }}</p>
            </div>
          </header>
          <DashboardPreview v-if="now.widgets.length" :key="`${at}:${JSON.stringify(now.variables)}`" :dashboard="now" />
          <p v-else class="imp__hint">{{ t(nothing ? 'dashboards.grafana.nothing' : 'dashboards.view.empty') }}</p>
        </aside>
      </div>

      <footer class="imp__foot">
        <UiButton variant="ghost" @click="reset"><ArrowLeft />{{ t('dashboards.transfer.another') }}</UiButton>
        <p v-if="error" class="imp__error" role="alert">{{ error }}</p>
        <span v-else class="imp__spacer" />
        <UiButton variant="ghost" class="hide-sm" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="busy || !picked || nothing" @click="save">
          {{ list.length > 1 ? t('dashboards.transfer.saveMany', picked) : replacing ? t('dashboards.transfer.replace') : t('dashboards.transfer.save') }}
        </UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.idrop {
  position: fixed;
  inset: 0;
  z-index: 120;
  display: grid;
  place-items: center;
  padding: 24px;
  background: rgb(var(--scrim));
  backdrop-filter: blur(3px);
  pointer-events: none;
}

.idrop span {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 22px 30px;
  border-radius: var(--radius-elevatedcards);
  font-size: 15px;
  font-weight: 500;
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle-2);
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.15s;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

.imp {
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.imp--check {
  height: min(860px, calc(100dvh - 144px));
}

.imp__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 18px 20px 14px 24px;
}

.imp--check .imp__head {
  border-bottom: 1px solid var(--border-hairline);
}

.imp__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.imp__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.imp__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

/* ——— Where from ——— */
.imp__pick {
  display: flex;
  flex-direction: column;
  gap: 18px;
  min-height: 0;
  overflow-y: auto;
  padding: 4px 24px 20px;
}

.imp__file {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 5px;
  padding: 26px 20px;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-card);
  text-align: center;
  cursor: pointer;
  transition: background 0.15s, border-color 0.15s;
}

.imp__file:hover,
.imp__file:focus-within {
  border-color: var(--color-ink-black);
  background: var(--color-fog-white);
}

.imp__file input {
  position: absolute;
  inset: 0;
  opacity: 0;
  cursor: pointer;
}

.imp__file svg {
  margin-bottom: 4px;
  color: var(--color-slate-gray);
}

.imp__file b {
  font-size: 14px;
  font-weight: 500;
}

.imp__file small {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.f {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.f > span {
  font-size: 12px;
  color: var(--color-slate-gray);
}

textarea {
  width: 100%;
  padding: 10px 12px;
  border: 0;
  border-radius: 10px;
  outline: none;
  resize: vertical;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.5;
  background: var(--surface-card-mist);
}

textarea:focus {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

/* ——— What you get ——— */
.imp__body {
  display: grid;
  grid-template-columns: 396px minmax(0, 1fr);
  flex: 1;
  min-height: 0;
}

.imp__form,
.imp__preview {
  min-height: 0;
  overflow-y: auto;
}

.imp__form {
  display: flex;
  flex-direction: column;
  gap: 26px;
  padding: 20px 24px 28px;
}

.imp__form section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.imp__form h3 {
  font-size: 13.5px;
  font-weight: 500;
}

.imp__hint {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.imp__form h3 + .imp__hint {
  margin-top: -6px;
}

.imp__list {
  display: flex;
  flex-direction: column;
  max-height: 236px;
  margin: 0 -10px;
  overflow-y: auto;
}

.imp__list li {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: none;
  padding-left: 10px;
  border-radius: 9px;
}

.imp__list li:hover {
  background: var(--hover-bg);
}

.imp__list li.is-on {
  background: var(--active-bg);
}

.imp__list input {
  flex: none;
  width: 15px;
  height: 15px;
  accent-color: var(--color-ink-black);
}

.imp__list button {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  height: 34px;
  padding-right: 10px;
  font-size: 13px;
  text-align: left;
}

.imp__list span {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.imp__list small {
  flex: none;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.imp__list .is-off span {
  color: var(--color-ash-gray);
}

.imp__names {
  display: flex;
  flex-direction: column;
}

.imp__names li {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 156px;
  align-items: center;
  gap: 12px;
  padding: 9px 0;
}

.imp__names li + li {
  border-top: 1px solid var(--line);
}

.imp__name {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.imp__name b {
  font-size: 13px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.imp__name small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.imp__sample {
  margin-right: auto;
}

.imp__ok {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.imp__ok svg {
  flex: none;
  color: var(--status-ok);
}

.imp__preview {
  padding: 20px 22px 28px;
  border-left: 1px solid var(--border-hairline);
  background: var(--color-fog-white);
  transition: opacity 0.15s;
}

.imp__preview.is-off {
  opacity: 0.45;
}

.imp__preview > header {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
}

.imp__preview > header div {
  min-width: 0;
}

.imp__preview h3 {
  font-size: 16px;
  font-weight: 500;
}

.imp__preview header p {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.imp__badge {
  display: grid;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  color: #fff;
}

.imp__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

.imp__spacer {
  flex: 1;
}

.imp__error {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  line-height: 1.4;
  color: var(--status-crit);
}

@media (max-width: 899.98px) {
  .imp--check {
    height: auto;
  }
  .imp__body {
    display: block;
    overflow-y: auto;
  }
  .imp__form,
  .imp__preview {
    overflow: visible;
  }
  .imp__preview {
    border-top: 1px solid var(--border-hairline);
    border-left: 0;
  }
}
</style>
