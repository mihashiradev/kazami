<script setup>
import { computed, onScopeDispose, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Check, LoaderCircle, TriangleAlert, X } from 'lucide-vue-next'
import { linkExporter, useConnection, useServices, useTypeRules } from '@backend/services'
import { useScrapeTargets, useSources } from '@backend/sources'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStepper from '@/components/ui/UiStepper.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import AccessFields from './AccessFields.vue'
import { useAction } from '@/composables/useAction'
import { groupOf } from '@/lib/exporters'
import { TYPES, accessCode, accessValid, consoleCode, emptyAccess, typeOptions } from '@/lib/types'
import { t } from '@/i18n'

// Program metrics: a command that gives read-only access, and a check.
// Without service it is a new service: a program on a host without a container, the first step chooses what and where
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ service: { type: Object, default: null } })

const router = useRouter()
const { hosts, canConnect } = useServices()
const targets = useScrapeTargets()
const { sources } = useSources()
const connection = useConnection()
const { busy, error, fields, run, clear } = useAction()

const step = ref('access')
const draft = ref({ type: 'postgres', host: '', name: '' })
const form = ref(emptyAccess('postgres', false))
const result = ref(null)
const withRules = ref(true)
/** @type {AbortController | null} */
let checking = null

const type = computed(() => props.service?.type ?? draft.value.type)
const label = computed(() => TYPES[type.value].label)
const steps = computed(() => [...(props.service ? [] : ['what']), 'access', 'check'])
const at = computed(() => steps.value.indexOf(step.value))
const NAMES = { what: t('services.connect.stepWhat'), access: t('services.connect.stepAccess'), check: t('services.connect.stepCheck') }
const hostOptions = computed(() => hosts.value.filter((h) => h.host.online && h.project.id && canConnect(h.project.id)).map((h) => h.id))
const project = computed(() => (props.service ? props.service.project : hosts.value.find((h) => h.id === draft.value.host)?.project)?.id ?? null)
const rules = useTypeRules(() => type.value, () => project.value)
const missing = computed(() => (rules.canSet.value ? (rules.rules.value ?? []).filter((r) => !r.on).map((r) => r.key) : []))

// The agent polls the containers of one host itself, so connecting is one per host
const boxes = computed(() => props.service?.containers ?? [])
const places = computed(() =>
  props.service
    ? props.service.hosts.map((host) => {
        const c = boxes.value.find((x) => x.host === host)
        return { host, ...(c && { container: groupOf(c.name, c.compose, c.service) }) }
      })
    : [{ host: draft.value.host }],
)
/** Why it cannot be connected although the program is there */
const blocker = computed(() => {
  if (!project.value) return t('services.connect.noProject')
  for (const { host } of places.value) {
    const h = targets.hosts.value.find((x) => x.name === host)
    if (!h) return t('services.connect.noRights', { host })
    if (h.reason === 'off') return t('services.connect.hostOff', { host })
    if (h.reason || !h.programs.length) return t('services.connect.hostOld', { host })
    if (!h.programs.includes(type.value)) return t('services.connect.noExporter', { host, type: label.value })
  }
  return ''
})

watch(open, (v) => {
  clear()
  result.value = null
  picking.value = false
  checking?.abort()
  if (!v) return void connection.drop()
  step.value = steps.value[0]
  draft.value = { type: 'postgres', host: hostOptions.value[0] ?? '', name: '' }
  form.value = emptyAccess(type.value, boxes.value.length > 0)
  withRules.value = true
})
watch(type, () => (form.value = emptyAccess(type.value, boxes.value.length > 0)))
watch(form, () => (result.value = null), { deep: true })
onScopeDispose(() => checking?.abort())

const code = computed(() => accessCode(form.value))
const shell = computed(() => (boxes.value.length ? consoleCode(type.value, boxes.value[0].name, boxes.value[0].image) : ''))

async function check() {
  const mine = (checking = new AbortController())
  result.value = null
  const name = props.service?.name ?? draft.value.name.trim()
  const found = await run(() => connection.check({ project: project.value, name, places: places.value }, form.value, mine.signal))
  if (!mine.signal.aborted && found && found !== true) result.value = found
}
function next() {
  if (step.value === 'check') return finish()
  step.value = steps.value[at.value + 1]
}
function back() {
  if (!at.value) return void (open.value = false)
  checking?.abort()
  step.value = steps.value[at.value - 1]
}
async function finish() {
  const id = await run(async () => {
    if (withRules.value && missing.value.length) await rules.set(missing.value, true)
    return connection.done(props.service)
  })
  if (!id) return
  open.value = false
  if (id !== true) router.push(`/services/${id}`)
}
const ready = computed(() => {
  if (step.value === 'what') return !!draft.value.name.trim() && !!draft.value.host
  if (blocker.value) return false
  return step.value === 'check' ? !!result.value?.usable && !busy.value : accessValid(form.value)
})

// ——— The exporter is already there ———
const picking = ref(false)
const exporter = ref('')
const exporters = computed(() => {
  if (!props.service || !boxes.value.length) return []
  const like = (s) => new RegExp(`${type.value.slice(0, 5)}.*exporter`).test(`${s.scrape.container} ${s.name}`.toLowerCase())
  return sources.value
    .filter((s) => s.kind === 'scrape' && s.scrape && !s.scrape.type && s.project === project.value)
    .sort((a, b) => like(b) - like(a) || a.name.localeCompare(b.name))
    .map((s) => ({ value: s.id, label: s.name }))
})
function pick() {
  picking.value = true
  exporter.value = exporters.value[0].value
}
async function attach() {
  if (await run(() => linkExporter(exporter.value, props.service))) open.value = false
}
</script>

<template>
  <UiModal v-model:open="open" :width="600" :max-height="760" :label="service ? t('services.connect.title', { type: label }) : t('services.connect.titleAdd')">
    <div class="cm">
      <header class="cm__head">
        <div>
          <h2>{{ service ? t('services.connect.title', { type: label }) : t('services.connect.titleAdd') }}</h2>
          <p>{{ service ? t('services.connect.subtitle') : t('services.connect.subtitleAdd') }}</p>
        </div>
        <button type="button" class="cm__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="cm__body">
        <UiStepper :steps="steps.map((s) => NAMES[s])" :current="at" />

        <template v-if="step === 'what'">
          <template v-if="hostOptions.length">
            <label class="k-field"><span>{{ t('services.connect.type') }}</span><UiSelect v-model="draft.type" :options="typeOptions" /></label>
            <label class="k-field"><span>{{ t('services.connect.host') }}</span><UiSelect v-model="draft.host" :options="hostOptions" /></label>
            <label class="k-field"><span>{{ t('services.connect.name') }}</span><input v-model="draft.name" class="k-input" maxlength="100" placeholder="orders-db" /></label>
          </template>
          <p v-else>{{ t('services.connect.noHosts') }}</p>
        </template>

        <p v-else-if="blocker" class="cm__result is-crit"><X :size="16" aria-hidden="true" />{{ blocker }}</p>

        <template v-else-if="step === 'access'">
          <p>{{ t(`services.connect.access.${type}`) }}</p>
          <UiCodeBlock v-if="shell" :code="shell" :title="t('services.connect.shell', { host: places[0].host })" />
          <p v-if="shell && type === 'postgres'" class="cm__note">{{ t('services.connect.superuser') }}</p>
          <UiCodeBlock :code="code" lang="text" :title="type === 'nginx' ? 'kazami.conf' : type === 'redis' ? 'redis-cli' : 'SQL'" />
          <p class="cm__note">{{ t(`services.connect.after.${type}`) }}</p>
          <div v-if="exporters.length" class="cm__own">
            <button v-if="!picking" type="button" @click="pick">{{ t('services.connect.haveExporter') }}</button>
            <label v-else class="k-field">
              <span>{{ t('services.connect.exporter') }}</span>
              <span class="cm__check">
                <UiSelect v-model="exporter" :options="exporters" />
                <UiButton variant="ghost" :disabled="busy" @click="attach">{{ t('services.connect.useExporter') }}</UiButton>
              </span>
            </label>
          </div>
        </template>

        <template v-else>
          <AccessFields v-model:form="form" :fields="fields" />
          <div>
            <UiButton :variant="result?.ok ? 'ghost' : 'primary'" :disabled="busy || !accessValid(form)" @click="check">
              <LoaderCircle v-if="busy" class="cm__spin" />{{ busy ? t('services.connect.checking') : t('services.connect.check') }}
            </UiButton>
          </div>
          <p v-if="busy" class="cm__note" role="status">{{ t('services.connect.waiting') }}</p>
          <p v-if="result" class="cm__result" :class="result.ok ? 'is-ok' : result.usable ? 'is-warn' : 'is-crit'" role="status">
            <component :is="result.ok ? Check : result.usable ? TriangleAlert : X" :size="16" aria-hidden="true" />{{ result.ok ? t('services.connect.ok', { type: label }) : result.text }}
          </p>
          <UiSwitch v-if="result?.usable && missing.length" v-model="withRules">{{ t('services.connect.rules', { type: label }, missing.length) }}</UiSwitch>
        </template>
        <p v-if="error && !Object.keys(fields).length" class="cm__result is-crit" role="alert"><X :size="16" aria-hidden="true" />{{ error }}</p>
      </div>

      <footer class="cm__foot">
        <UiButton variant="ghost" @click="back">{{ at ? t('services.connect.back') : t('common.cancel') }}</UiButton>
        <UiButton variant="primary" :disabled="!ready" @click="next">{{ step === 'check' ? t('services.connect.done') : t('services.connect.next') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.cm {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.cm__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.cm__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.cm__head p {
  margin-top: 4px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.cm__x {
  display: grid;
  place-items: center;
  flex: none;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.cm__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.cm__body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-height: 300px;
  overflow-y: auto;
  padding: 20px 24px;
  font-size: 13.5px;
  line-height: 1.5;
}

.cm__note {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.cm__check {
  display: flex;
  gap: 8px;
}

.cm__check > :first-child {
  flex: 1;
  min-width: 0;
}

.cm__result {
  display: flex;
  gap: 9px;
  padding: 11px 14px;
  border-radius: 12px;
}

.cm__result svg {
  flex: none;
  margin-top: 2px;
}

.cm__result.is-ok {
  background: color-mix(in srgb, var(--status-ok) 11%, transparent);
}

.cm__result.is-ok svg {
  color: var(--status-ok);
}

.cm__result.is-crit {
  color: var(--crit-text);
  background: color-mix(in srgb, var(--status-crit) 9%, transparent);
}

.cm__result.is-warn {
  color: var(--warn-text);
  background: color-mix(in srgb, var(--status-warn) 11%, transparent);
}

.cm__own button:not([class]) {
  font-size: 13px;
  text-decoration: underline;
  text-decoration-color: var(--line-strong);
  text-underline-offset: 3px;
  color: var(--color-slate-gray);
}

.cm__own button:not([class]):hover {
  color: var(--color-ink-black);
}

.cm__spin {
  animation: cm-spin 0.9s linear infinite;
}

@keyframes cm-spin {
  to {
    transform: rotate(360deg);
  }
}

.cm__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}
</style>
