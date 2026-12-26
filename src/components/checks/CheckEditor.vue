<script setup>
import { computed, onScopeDispose, ref, watch } from 'vue'
import { Check, ChevronRight, LoaderCircle, X } from 'lucide-vue-next'
import { removeCheck, saveCheck, tryCheck, useCheckTargets } from '@backend/checks'
import UiButton from '@/components/ui/UiButton.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction } from '@/composables/useAction'
import { INTERVALS, KINDS, RECORDS, certOf, certText, emptyForm, everyText, formOf, msText, nameOf, reasonText } from '@/lib/checks'
import { t } from '@/i18n'

// A check: the address, who requests it and how often. The address is usually enough, the rest is collapsed
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  check: { type: Object, default: null }, // without it, a new one
  project: { type: String, default: null }, // the project it was opened from
})
const emit = defineEmits(['saved', 'removed'])

const targets = useCheckTargets()
const { busy, error, fields, run, clear } = useAction()
const trial = useAction()
const form = ref(emptyForm())
const result = ref(null)
const more = ref(false)
const sure = ref(false)

const projectOptions = computed(() => [
  ...(targets.noProject.value ? [{ value: '', label: t('checks.form.noProject') }] : []),
  ...targets.projects.value.map((p) => ({ value: p.id, label: p.name })),
])
const project = computed({ get: () => form.value.project ?? '', set: (v) => (form.value.project = v || null) })
// A host that already runs the check stays in the list, even if it cannot be given new ones
const hostOptions = computed(() => {
  const list = targets.hosts.value
  const mine = props.check?.host
  return [
    { value: '', label: t('checks.hub') },
    ...(mine && !list.some((h) => h.name === mine) ? [{ value: mine, label: mine }] : []),
    ...list.map((h) => ({ value: h.name, label: h.reason ? t(h.reason === 'off' ? 'checks.form.hostOff' : 'checks.form.hostOld', { host: h.name }) : h.name, disabled: !!h.reason && h.name !== mine })),
  ]
})
const kindOptions = Object.entries(KINDS).map(([value, k]) => ({ value, label: k.label }))
const everyOptions = computed(() => [...new Set([...INTERVALS, form.value.intervalS])].sort((a, b) => a - b).map((value) => ({ value, label: everyText(value) })))
const waitOptions = computed(() => [...new Set([2, 5, 10, form.value.timeoutS])].sort((a, b) => a - b).map((value) => ({ value, label: everyText(value) })))

watch(open, (v) => {
  if (!v) return
  clear()
  trial.clear()
  result.value = null
  sure.value = false
  form.value = props.check ? formOf(props.check) : emptyForm(props.project ?? (targets.noProject.value ? null : (targets.projects.value[0]?.id ?? null)))
  const f = form.value
  more.value = !!(f.status || f.text || f.insecure || f.server || f.method !== 'GET' || f.timeoutS !== 10)
}, { immediate: true })
let asked = 0
onScopeDispose(() => asked++)
// The answer is for what was asked: the name and the project do not affect it
watch(() => JSON.stringify({ ...form.value, name: '', project: '', intervalS: 0 }), () => ((result.value = null), asked++, trial.clear()))

const ready = computed(() => !!form.value.target.trim())
const errors = computed(() => ({ ...trial.fields.value, ...fields.value }))
async function test() {
  const mine = ++asked
  const found = await trial.run(() => tryCheck(form.value))
  if (mine === asked && found) result.value = found
}
const answer = computed(() => {
  const r = result.value
  if (!r) return null
  const cert = certOf(r.cert)
  return { ok: r.ok, text: r.ok ? [t('checks.form.tryOk', { ms: msText(r.ms) }), cert && t('checks.form.tryCert', { days: certText(cert) })].filter(Boolean).join(', ') : reasonText(r) }
})
// A refusal with no field visible in the form
const SHOWN = ['target', 'name', 'host', 'project', 'options.status', 'options.text', 'options.expect', 'options.server']
const other = computed(() => (error.value && !Object.keys(fields.value).some((k) => SHOWN.includes(k)) ? error.value : trial.error.value && !Object.keys(trial.fields.value).some((k) => SHOWN.includes(k)) ? trial.error.value : ''))

async function save() {
  const id = await run(() => saveCheck(props.check, form.value))
  if (!id) return void (Object.keys(fields.value).some((k) => k.startsWith('options.')) && (more.value = true))
  open.value = false
  emit('saved', id)
}
async function remove() {
  if (!sure.value) return void (sure.value = true)
  if (!(await run(() => removeCheck(props.check.id)))) return
  open.value = false
  emit('removed')
}
</script>

<template>
  <UiModal v-model:open="open" :width="620" :max-height="780" :label="check ? t('checks.form.title') : t('checks.form.titleNew')">
    <form class="ce" @submit.prevent="ready && save()">
      <header class="ce__head">
        <h2>{{ check ? t('checks.form.title') : t('checks.form.titleNew') }}</h2>
        <button type="button" class="ce__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="ce__body">
        <UiSegmented v-model="form.kind" :options="kindOptions" size="sm" :label="t('checks.form.kind')" />

        <div class="k-field">
          <span><label for="check-target">{{ t(`checks.form.target.${form.kind}`) }}</label></span>
          <span class="ce__target">
            <input id="check-target" v-model="form.target" class="k-input" maxlength="2000" autocomplete="off" spellcheck="false" :placeholder="KINDS[form.kind].placeholder" />
            <UiButton v-if="!form.host" type="button" variant="ghost" :disabled="!ready || trial.busy.value" @click="test">
              <LoaderCircle v-if="trial.busy.value" class="ce__spin" />{{ t(trial.busy.value ? 'checks.form.trying' : 'checks.form.try') }}
            </UiButton>
          </span>
          <small v-if="errors.target" class="is-err">{{ errors.target }}</small>
          <p v-else-if="answer" class="ce__answer" :class="answer.ok ? 'is-ok' : 'is-crit'" role="status"><component :is="answer.ok ? Check : X" :size="15" aria-hidden="true" />{{ answer.text }}</p>
          <small v-else-if="form.host">{{ t('checks.form.tryHost') }}</small>
        </div>

        <div v-if="form.kind === 'dns'" class="ce__row">
          <label class="k-field"><span>{{ t('checks.form.record') }}</span><UiSelect v-model="form.record" :options="RECORDS" /></label>
          <label class="k-field">
            <span>{{ t('checks.form.expect') }}</span>
            <input v-model="form.expect" class="k-input" maxlength="200" spellcheck="false" placeholder="203.0.113.20" />
            <small v-if="errors['options.expect']" class="is-err">{{ errors['options.expect'] }}</small>
            <small v-else>{{ t('checks.form.expectHint') }}</small>
          </label>
        </div>
        <div v-if="form.kind === 'tcp'">
          <UiSwitch v-model="form.tls">{{ t('checks.form.tls') }}</UiSwitch>
          <small class="ce__hint">{{ t('checks.form.tlsHint') }}</small>
        </div>

        <div class="ce__row">
          <label class="k-field">
            <span>{{ t('checks.form.name') }}</span>
            <input v-model="form.name" class="k-input" maxlength="100" :placeholder="nameOf(form.target) || nameOf(KINDS[form.kind].placeholder)" />
            <small v-if="errors.name" class="is-err">{{ errors.name }}</small>
          </label>
          <label v-if="projectOptions.length > 1" class="k-field">
            <span>{{ t('checks.form.project') }}</span>
            <UiSelect v-model="project" :options="projectOptions" />
            <small v-if="errors.project" class="is-err">{{ errors.project }}</small>
          </label>
        </div>

        <div class="ce__row">
          <label class="k-field">
            <span>{{ t('checks.form.from') }}</span>
            <UiSelect v-model="form.host" :options="hostOptions" />
            <small v-if="errors.host" class="is-err">{{ errors.host }}</small>
          </label>
          <div class="k-field ce__every">
            <span>{{ t('checks.form.every') }}</span>
            <UiSegmented v-model="form.intervalS" :options="everyOptions" size="sm" :label="t('checks.form.every')" />
          </div>
        </div>
        <small class="ce__hint">{{ t('checks.form.fromHint') }}</small>

        <button type="button" class="ce__more" :aria-expanded="more" @click="more = !more"><ChevronRight :size="14" :class="{ 'is-open': more }" aria-hidden="true" />{{ t('checks.form.more') }}</button>
        <div v-if="more" class="ce__box">
          <template v-if="form.kind === 'http'">
            <div class="ce__row">
              <label class="k-field">
                <span>{{ t('checks.form.text') }}</span>
                <input v-model="form.text" class="k-input" maxlength="200" />
                <small v-if="errors['options.text']" class="is-err">{{ errors['options.text'] }}</small>
              </label>
              <div class="k-field ce__every">
                <span>{{ t('checks.form.textMode') }}</span>
                <UiSegmented
                  v-model="form.noText"
                  :options="[
                    { value: false, label: t('checks.form.textHas') },
                    { value: true, label: t('checks.form.textNot') },
                  ]"
                  size="sm"
                  :label="t('checks.form.textMode')"
                />
              </div>
            </div>
            <div class="ce__row">
              <label class="k-field">
                <span>{{ t('checks.form.status') }}</span>
                <input v-model="form.status" class="k-input" spellcheck="false" placeholder="200-399" />
                <small v-if="errors['options.status']" class="is-err">{{ errors['options.status'] }}</small>
              </label>
              <label class="k-field"><span>{{ t('checks.form.method') }}</span><UiSelect v-model="form.method" :options="['GET', 'HEAD']" /></label>
            </div>
          </template>
          <label v-if="form.kind === 'dns'" class="k-field">
            <span>{{ t('checks.form.server') }}</span>
            <input v-model="form.server" class="k-input" spellcheck="false" placeholder="1.1.1.1" />
            <small v-if="errors['options.server']" class="is-err">{{ errors['options.server'] }}</small>
            <small v-else>{{ t('checks.form.serverHint') }}</small>
          </label>
          <div class="k-field ce__every">
            <span>{{ t('checks.form.timeout') }}</span>
            <UiSegmented v-model="form.timeoutS" :options="waitOptions" size="sm" :label="t('checks.form.timeout')" />
          </div>
          <div v-if="form.kind === 'http' || (form.kind === 'tcp' && form.tls)">
            <UiSwitch v-model="form.insecure">{{ t('checks.form.insecure') }}</UiSwitch>
            <small class="ce__hint">{{ t('checks.form.insecureHint') }}</small>
          </div>
        </div>
        <p v-if="other" class="is-err" role="alert">{{ other }}</p>
      </div>

      <footer class="ce__foot">
        <UiButton v-if="check" type="button" variant="quiet" class="ce__delete" :class="{ 'is-err': sure }" :disabled="busy" @click="remove">{{ t(sure ? 'checks.form.removeSure' : 'checks.form.remove') }}</UiButton>
        <UiButton type="button" variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton type="submit" variant="primary" :disabled="!ready || busy">{{ t(check ? 'common.save' : 'common.add') }}</UiButton>
      </footer>
    </form>
  </UiModal>
</template>

<style scoped>
.ce {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.ce__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 12px 24px;
}

.ce h2 {
  font-size: 17px;
  font-weight: 500;
}

.ce__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.ce__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.ce__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: stretch;
  gap: 18px;
  min-height: 0;
  overflow-y: auto;
  padding: 6px 24px 24px;
}

.ce__body > :first-child,
.ce__every {
  align-items: flex-start;
}

.ce__body > :first-child {
  align-self: flex-start;
  max-width: 100%;
}

.ce__target {
  display: flex;
  gap: 8px;
}

.ce__target .k-input {
  flex: 1;
  min-width: 0;
}

.ce__answer {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
}

.ce__row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 230px), 1fr));
  gap: 18px;
}

.ce__hint {
  display: block;
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.45;
  color: var(--color-ash-gray);
}

.ce__body > .ce__hint {
  margin-top: -12px;
}

.ce__more {
  display: flex;
  align-items: center;
  align-self: flex-start;
  gap: 6px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.ce__more:hover {
  color: var(--color-ink-black);
}

.ce__more svg {
  transition: transform 0.15s;
}

.ce__more .is-open {
  transform: rotate(90deg);
}

.ce__box {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.ce__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

.ce__delete {
  margin-right: auto;
}

.ce .is-err,
.ce .is-crit {
  font-size: 12.5px;
  color: var(--crit-text);
}

.ce .is-ok {
  color: var(--status-ok);
}

.ce__spin {
  animation: ce-spin 0.9s linear infinite;
}

@keyframes ce-spin {
  to {
    transform: rotate(1turn);
  }
}
</style>
