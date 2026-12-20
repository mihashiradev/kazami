<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ChevronDown, CircleAlert, CircleCheck, CircleDashed, KeyRound, LoaderCircle, PlugZap, TriangleAlert } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useSettings } from '@/composables/useSettings'
import {
  AWS_CLASSES,
  AWS_REGIONS,
  COMPAT_PRESETS,
  PROVIDERS,
  R2_CLASSES,
  compatPreset,
  endpointOf,
  fingerprint,
  iamPolicy,
  secretError,
  urlOf,
  validate,
} from '@/data/s3'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Where the hub puts backups: Amazon S3, Cloudflare R2 or any S3-compatible storage.
// Each provider has its own fields: what was entered is not lost on switching.
const st = useSettings()
const s = computed(() => st.state.data.backups.storage)
const c = computed(() => s.value[s.value.provider])

const errors = computed(() => validate(s.value))
const touched = reactive({})
const err = (field) => (touched[field] || tested.value ? errors.value[field] : '')
const touch = (field) => (touched[field] = true)
watch(() => s.value.provider, () => {
  Object.keys(touched).forEach((k) => delete touched[k])
  tested.value = false
  run.value = null
})

// ——— S3-compatible: presets ———
const preset = computed(() => compatPreset(s.value.s3.preset))
function applyPreset(p) {
  Object.assign(s.value.s3, { preset: p.id, endpoint: p.endpoint, region: p.region, pathStyle: p.pathStyle })
}
const compatRegions = computed(() => preset.value.regions?.map((r) => ({ value: r, label: r })) ?? null)
function onCompatRegion(r) {
  s.value.s3.region = r
  if (preset.value.tpl) s.value.s3.endpoint = preset.value.tpl(r)
}
const insecure = computed(() => s.value.provider === 's3' && /^http:\/\//.test(s.value.s3.endpoint))

const awsClass = computed(() => AWS_CLASSES.find((x) => x.value === s.value.aws.storageClass))
const r2Class = computed(() => R2_CLASSES.find((x) => x.value === s.value.r2.storageClass))
const sseAws = [
  { value: 'AES256', label: 'SSE-S3' },
  { value: 'aws:kms', label: 'SSE-KMS' },
]
const sseCompat = [
  { value: 'none', label: t('common.none') },
  { value: 'AES256', label: 'AES-256 (SSE-S3)' },
]
const authOptions = [
  { value: 'keys', label: t('settings.storage.authKeys') },
  { value: 'role', label: t('settings.storage.authRole') },
]
const jurisdictions = [
  { value: 'default', label: t('settings.storage.jurDefault') },
  { value: 'eu', label: t('settings.storage.jurEu') },
]
const usesKeys = computed(() => !(s.value.provider === 'aws' && s.value.aws.auth === 'role'))

// ——— Secret: entered once, after that only the tail is visible ———
const secretDraft = ref('')
const secretEditing = ref(false)
const secretErr = ref('')
watch(() => s.value.provider, () => secretState())
function secretState() {
  secretDraft.value = ''
  secretErr.value = ''
  secretEditing.value = false
}
function saveSecret() {
  const e = secretError(s.value.provider, secretDraft.value)
  if (e) return (secretErr.value = e)
  st.setStorageSecret(s.value.provider, secretDraft.value)
  secretState()
}
const daysAgo = (ms) => {
  const d = Math.round((Date.now() - ms) / 86400000)
  return d < 1 ? t('settings.today') : t('settings.daysAgo', { n: d })
}

// ——— Connection check: step by step ———
const STEPS = [
  { key: 'endpoint', label: t('settings.storage.stepEndpoint') },
  { key: 'auth', label: t('settings.storage.stepAuth') },
  { key: 'bucket', label: t('settings.storage.stepBucket') },
  { key: 'write', label: t('settings.storage.stepWrite') },
  { key: 'read', label: t('settings.storage.stepRead') },
  { key: 'delete', label: t('settings.storage.stepDelete') },
]
const run = ref(null) // { step: index, states: {key: 'ok'|'fail'|'wait'}, error }
const tested = ref(false)
const testing = computed(() => run.value && run.value.step < STEPS.length && !run.value.done)

function failureOf() {
  const e = errors.value
  const p = s.value.provider
  if (e.endpoint || e.accountId) return { at: 'endpoint', error: e.endpoint || t('settings.storage.failConnect', { error: e.accountId }) }
  if (e.accessKeyId || e.secret) {
    const code = p === 'aws' ? 'InvalidAccessKeyId' : 'SignatureDoesNotMatch'
    return { at: 'auth', error: `403 ${code}: ${e.accessKeyId || e.secret}` }
  }
  if (e.bucket) return { at: 'bucket', error: `NoSuchBucket: ${e.bucket}` }
  if (e.prefix) return { at: 'write', error: t('settings.storage.failPrefix', { error: e.prefix }) }
  if (e.kmsKeyId) return { at: 'write', error: `KMS.NotFoundException: ${e.kmsKeyId}` }
  return null
}

async function test() {
  tested.value = true
  const fail = failureOf()
  const states = Object.fromEntries(STEPS.map((x) => [x.key, 'wait']))
  run.value = { step: 0, states, error: '', done: false }
  const t0 = performance.now()
  for (let i = 0; i < STEPS.length; i++) {
    run.value.step = i
    run.value.states[STEPS[i].key] = 'run'
    await new Promise((r) => setTimeout(r, 280 + Math.random() * 220))
    if (fail?.at === STEPS[i].key) {
      run.value.states[STEPS[i].key] = 'fail'
      run.value.error = fail.error
      run.value.done = true
      st.setStorageTest({ ok: false, error: fail.error, provider: s.value.provider, fingerprint: fingerprint(s.value) })
      return
    }
    run.value.states[STEPS[i].key] = 'ok'
  }
  run.value.done = true
  const ms = Math.round((performance.now() - t0) / STEPS.length / 4)
  st.setStorageTest({ ok: true, ms, provider: s.value.provider, fingerprint: fingerprint(s.value) })
}

const last = computed(() => s.value.lastTest)
const stale = computed(() => {
  const l = last.value
  if (!l) return false
  if (l.provider !== s.value.provider) return true
  return !!l.fingerprint && l.fingerprint !== fingerprint(s.value)
})
// New settings: we hide the old run of steps
watch(() => fingerprint(s.value), () => run.value?.done && (run.value = null))

const example = computed(() => `${urlOf(s.value)}kazami-hub-2026-12-20T03-00Z.tar.zst`)
const helpOpen = ref(false)
</script>

<template>
  <SettingsSection :title="t('settings.storage.title')" class="is-full sto">
    <template #description>{{ t('settings.storage.description') }}</template>
    <template #actions>
      <UiButton variant="ghost" size="sm" :disabled="testing" @click="test">
        <LoaderCircle v-if="testing" class="is-spin" />
        <PlugZap v-else />
        {{ t('settings.storage.test') }}
      </UiButton>
    </template>

    <!-- Provider -->
    <div class="sto__providers" role="radiogroup" :aria-label="t('settings.storage.providerAria')">
      <button
        v-for="p in PROVIDERS"
        :key="p.id"
        type="button"
        role="radio"
        class="prov"
        :class="[`is-${p.id}`, { 'is-on': s.provider === p.id }]"
        :aria-checked="s.provider === p.id"
        @click="s.provider = p.id"
      >
        <span class="prov__mark">{{ p.short }}</span>
        <span class="prov__text">
          <b>{{ p.name }}</b>
          <small>{{ p.hint }}</small>
        </span>
      </button>
    </div>

    <!-- S3-compatible: quick presets -->
    <div v-if="s.provider === 's3'" class="sto__presets">
      <div class="sto__chips">
        <button
          v-for="p in COMPAT_PRESETS"
          :key="p.id"
          type="button"
          class="chip"
          :class="{ 'is-on': s.s3.preset === p.id }"
          @click="applyPreset(p)"
        >
          {{ p.name }}
        </button>
      </div>
      <p class="sto__hint">{{ preset.hint }} {{ t('settings.storage.presetNote') }}</p>
    </div>

    <div class="sto__panel">
      <!-- Where the files are -->
      <h3 class="sto__h">{{ t('settings.storage.location') }}</h3>
      <div class="sto__grid">
        <!-- Amazon S3 -->
        <template v-if="s.provider === 'aws'">
          <label class="k-field">
            <span>{{ t('settings.storage.region') }}</span>
            <UiSelect v-model="s.aws.region" :options="AWS_REGIONS" />
          </label>
          <label class="k-field">
            <span>{{ t('settings.storage.storageClass') }}</span>
            <UiSelect v-model="s.aws.storageClass" :options="AWS_CLASSES" />
            <small>{{ awsClass?.hint }}</small>
          </label>
        </template>

        <!-- Cloudflare R2 -->
        <template v-else-if="s.provider === 'r2'">
          <label class="k-field">
            <span>Account ID</span>
            <input v-model.trim="s.r2.accountId" class="k-input is-mono" :placeholder="t('settings.storage.accountIdPlaceholder')" maxlength="32" spellcheck="false" @blur="touch('accountId')" />
            <small v-if="err('accountId')" class="sto__err">{{ err('accountId') }}</small>
            <small v-else>{{ t('settings.storage.accountIdHint') }}</small>
          </label>
          <div class="k-field">
            <span>{{ t('settings.storage.jurisdiction') }}</span>
            <UiSegmented v-model="s.r2.jurisdiction" :options="jurisdictions" size="sm" :label="t('settings.storage.jurisdiction')" />
            <small>{{ s.r2.jurisdiction === 'eu' ? t('settings.storage.jurEuHint') : t('settings.storage.jurDefaultHint') }}</small>
          </div>
        </template>

        <!-- S3-compatible -->
        <template v-else>
          <label class="k-field sto__wide">
            <span>Endpoint</span>
            <input v-model.trim="s.s3.endpoint" class="k-input is-mono" placeholder="https://s3.example.com" spellcheck="false" @blur="touch('endpoint')" />
            <small v-if="err('endpoint')" class="sto__err">{{ err('endpoint') }}</small>
          </label>
          <label class="k-field">
            <span>{{ t('settings.storage.region') }}</span>
            <UiSelect v-if="compatRegions" :model-value="s.s3.region" :options="compatRegions" @update:model-value="onCompatRegion" />
            <input v-else v-model.trim="s.s3.region" class="k-input is-mono" placeholder="us-east-1" spellcheck="false" @blur="touch('region')" />
            <small v-if="err('region')" class="sto__err">{{ err('region') }}</small>
          </label>
          <div class="k-field">
            <span>{{ t('settings.storage.sseCompat') }}</span>
            <UiSegmented v-model="s.s3.sse" :options="sseCompat" size="sm" :label="t('settings.storage.sseAria')" />
            <small>{{ t('settings.storage.sseCompatHint') }}</small>
          </div>
        </template>

        <label class="k-field">
          <span>{{ t('settings.storage.bucket') }}</span>
          <input v-model.trim="c.bucket" class="k-input is-mono" placeholder="kazami-backups" maxlength="63" spellcheck="false" @blur="touch('bucket')" />
          <small v-if="err('bucket')" class="sto__err">{{ err('bucket') }}</small>
        </label>
        <label class="k-field">
          <span>{{ t('settings.storage.prefix') }}</span>
          <input v-model.trim="c.prefix" class="k-input is-mono" placeholder="hub/" spellcheck="false" @blur="touch('prefix')" />
          <small v-if="err('prefix')" class="sto__err">{{ err('prefix') }}</small>
          <small v-else>{{ t('settings.storage.prefixHint') }}</small>
        </label>

        <template v-if="s.provider === 'aws'">
          <div class="k-field">
            <span>{{ t('settings.storage.sseS3') }}</span>
            <UiSegmented v-model="s.aws.sse" :options="sseAws" size="sm" :label="t('settings.storage.sseAria')" />
            <small>{{ s.aws.sse === 'AES256' ? t('settings.storage.sseS3Hint') : t('settings.storage.sseKmsHint') }}</small>
          </div>
          <label v-if="s.aws.sse === 'aws:kms'" class="k-field">
            <span>{{ t('settings.storage.kmsKey') }}</span>
            <input v-model.trim="s.aws.kmsKeyId" class="k-input is-mono" placeholder="arn:aws:kms:eu-central-1:123456789012:key/…" spellcheck="false" @blur="touch('kmsKeyId')" />
            <small v-if="err('kmsKeyId')" class="sto__err">{{ err('kmsKeyId') }}</small>
            <small v-else>{{ t('settings.storage.kmsKeyHint') }}</small>
          </label>
        </template>

        <label v-if="s.provider === 'r2'" class="k-field">
          <span>{{ t('settings.storage.storageClass') }}</span>
          <UiSelect v-model="s.r2.storageClass" :options="R2_CLASSES" />
          <small>{{ t('settings.storage.r2ClassNote', { hint: r2Class?.hint ?? '' }) }}</small>
        </label>

        <div v-if="s.provider === 's3'" class="k-field sto__switches">
          <UiSwitch v-model="s.s3.pathStyle">{{ t('settings.storage.pathStyle') }}</UiSwitch>
          <small>{{ t('settings.storage.pathStyleHint', { example: s.s3.pathStyle ? `${s.s3.endpoint || 'endpoint'}/${s.s3.bucket || t('settings.storage.bucketWord')}` : `${t('settings.storage.bucketWord')}.endpoint` }) }}</small>
          <UiSwitch v-model="s.s3.verifyTls" :disabled="insecure">{{ t('settings.storage.verifyTls') }}</UiSwitch>
          <small v-if="insecure" class="sto__warn"><TriangleAlert :size="13" />{{ t('settings.storage.insecure') }}</small>
          <small v-else-if="!s.s3.verifyTls" class="sto__warn"><TriangleAlert :size="13" />{{ t('settings.storage.noTls') }}</small>
        </div>
      </div>

      <p v-if="s.provider !== 's3'" class="sto__endpoint">
        <span>Endpoint</span>
        <code>{{ endpointOf(s) }}</code>
        <UiCopyButton :text="endpointOf(s)" compact />
      </p>

      <!-- Access -->
      <h3 class="sto__h">{{ t('settings.storage.access') }}</h3>
      <div v-if="s.provider === 'aws'" class="sto__auth">
        <UiSegmented v-model="s.aws.auth" :options="authOptions" size="sm" :label="t('settings.storage.authAria')" />
        <p v-if="s.aws.auth === 'role'" class="sto__hint">{{ t('settings.storage.roleHint') }}</p>
      </div>

      <div v-if="usesKeys" class="sto__grid">
        <label class="k-field">
          <span>Access Key ID</span>
          <input
            v-model.trim="c.accessKeyId"
            class="k-input is-mono"
            :placeholder="s.provider === 'aws' ? 'AKIA…' : s.provider === 'r2' ? t('settings.storage.r2KeyIdPlaceholder') : 'Access key'"
            spellcheck="false"
            autocomplete="off"
            @blur="touch('accessKeyId')"
          />
          <small v-if="err('accessKeyId')" class="sto__err">{{ err('accessKeyId') }}</small>
        </label>

        <div class="k-field">
          <span>Secret Access Key</span>
          <div v-if="c.secret && !secretEditing" class="sto__secret">
            <KeyRound :size="14" />
            <code>••••••••{{ c.secret.last4 }}</code>
            <small>{{ t('settings.setAgo', { ago: daysAgo(c.secret.setAt) }) }}</small>
            <UiButton variant="quiet" size="sm" @click="secretEditing = true">{{ t('settings.replace') }}</UiButton>
          </div>
          <div v-else class="sto__secret-edit">
            <SecretInput v-model="secretDraft" :placeholder="t('settings.storage.secretPlaceholder')" :invalid="!!secretErr" @enter="saveSecret" />
            <UiButton variant="primary" size="sm" @click="saveSecret">{{ t('common.save') }}</UiButton>
            <UiButton v-if="c.secret" variant="quiet" size="sm" @click="secretState()">{{ t('common.cancel') }}</UiButton>
          </div>
          <small v-if="secretErr" class="sto__err">{{ secretErr }}</small>
          <small v-else-if="err('secret') && !secretEditing && !c.secret" class="sto__err">{{ err('secret') }}</small>
        </div>
      </div>

      <!-- Which permissions are needed -->
      <button type="button" class="sto__help" :aria-expanded="helpOpen" @click="helpOpen = !helpOpen">
        <ChevronDown :size="15" :class="{ 'is-open': helpOpen }" />
        {{ s.provider === 'aws' ? t('settings.storage.helpAws') : s.provider === 'r2' ? t('settings.storage.helpR2') : t('settings.storage.helpS3') }}
      </button>
      <Transition name="drop">
        <div v-if="helpOpen" class="sto__helpbody">
          <template v-if="s.provider === 'aws'">
            <p class="sto__hint">{{ s.aws.prefix ? t('settings.storage.awsMinPrefix') : t('settings.storage.awsMin') }}</p>
            <UiCodeBlock :code="iamPolicy(s)" lang="json" title="IAM policy" />
          </template>
          <ol v-else-if="s.provider === 'r2'" class="sto__steps">
            <li>{{ t('settings.storage.r2Step1') }}</li>
            <li>{{ s.r2.bucket ? t('settings.storage.r2Step2', { bucket: s.r2.bucket }) : t('settings.storage.r2Step2Any') }}</li>
            <li>{{ t('settings.storage.r2Step3') }}</li>
          </ol>
          <p v-else class="sto__hint">{{ s.s3.bucket ? t('settings.storage.s3Help', { bucket: s.s3.bucket }) : t('settings.storage.s3HelpAny') }}</p>
        </div>
      </Transition>
    </div>

    <!-- Result and check -->
    <div class="sto__result">
      <p class="sto__url">
        <i18n-t keypath="settings.storage.willBe">
          <template #url><code>{{ urlOf(s) }}</code></template>
        </i18n-t>
        <i18n-t keypath="settings.storage.forExample" tag="small">
          <template #file><code>{{ example }}</code></template>
        </i18n-t>
      </p>

      <ul v-if="run" class="steps">
        <li v-for="x in STEPS" :key="x.key" :class="`is-${run.states[x.key]}`">
          <LoaderCircle v-if="run.states[x.key] === 'run'" :size="15" class="is-spin" />
          <CircleCheck v-else-if="run.states[x.key] === 'ok'" :size="15" />
          <CircleAlert v-else-if="run.states[x.key] === 'fail'" :size="15" />
          <CircleDashed v-else :size="15" />
          {{ x.label }}
        </li>
      </ul>

      <p v-if="testing" class="sto__status">{{ t('settings.storage.checking', { target: endpointOf(s) || t('settings.storage.storageWord') }) }}</p>
      <p v-else-if="run?.error || (last && !last.ok && !stale)" class="sto__status is-err">
        <CircleAlert :size="15" />{{ run?.error || last.error }}
      </p>
      <p v-else-if="stale" class="sto__status is-warn"><TriangleAlert :size="15" />{{ t('settings.storage.stale') }}</p>
      <p v-else-if="last?.ok" class="sto__status is-ok">
        <CircleCheck :size="15" />{{ t('settings.storage.works', { ms: last.ms, when: stamp(last.at), by: last.by }) }}
      </p>
      <p v-else class="sto__status">{{ t('settings.storage.notTested') }}</p>
    </div>
  </SettingsSection>
</template>

<style scoped>
.sto__providers {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.prov {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px;
  border-radius: 14px;
  text-align: left;
  background: var(--color-paper-white);
  transition: box-shadow 0.15s;
}

.prov:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.prov.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.prov__mark {
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 10px;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.2px;
  color: #fff;
  background: var(--color-ink-black);
}

.prov.is-aws .prov__mark {
  background: #c46d3b;
}

.prov.is-r2 .prov__mark {
  background: #d9822b;
}

.prov.is-s3 .prov__mark {
  color: var(--color-ink-black);
  background: transparent;
  box-shadow: inset 0 0 0 1.5px var(--color-smoke-gray);
}

.prov__text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.prov__text b {
  font-size: 14px;
  font-weight: 500;
}

.prov__text small {
  font-size: 12px;
  line-height: 1.4;
  color: var(--color-slate-gray);
}

/* ——— Presets ——— */
.sto__presets {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sto__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.chip {
  height: 30px;
  padding: 0 12px;
  border-radius: 9999px;
  font-size: 13px;
  background: var(--color-paper-white);
  transition: box-shadow 0.15s;
}

.chip:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.chip.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

/* ——— Fields ——— */
.sto__panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 18px;
  border-radius: 14px;
  background: var(--color-paper-white);
}

.sto__panel .k-input {
  background: var(--surface-card-mist) !important;
}

.sto__h {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.sto__h:not(:first-child) {
  padding-top: 6px;
  border-top: 1px solid var(--border-hairline);
}

.sto__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px 18px;
}

.sto__wide {
  grid-column: 1 / -1;
}

.sto__grid .k-field small {
  line-height: 1.4;
}

.sto__err {
  color: var(--status-crit) !important;
}

.sto :deep(.ui-seg) {
  align-self: flex-start;
}

.sto__warn {
  display: flex;
  gap: 6px;
  color: #a8691a !important;
}

.sto__warn svg {
  flex: none;
  margin-top: 2px;
}

.sto__switches {
  gap: 6px !important;
}

.sto__hint {
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.sto__endpoint {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.sto__endpoint span {
  color: var(--color-slate-gray);
}

.sto__endpoint code,
.sto__url code,
.sto__secret code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  word-break: break-all;
}

.sto__auth {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sto__secret {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-height: 40px;
  font-size: 13px;
}

.sto__secret svg,
.sto__secret small {
  color: var(--color-slate-gray);
}

.sto__secret-edit {
  display: flex;
  align-items: center;
  gap: 6px;
}

.sto__secret-edit .secret {
  flex: 1;
  min-width: 0;
}

.sto__help {
  display: inline-flex;
  align-self: flex-start;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.sto__help:hover {
  color: var(--color-ink-black);
}

.sto__help svg {
  transition: transform 0.2s var(--ease-out);
}

.sto__help svg.is-open {
  transform: rotate(180deg);
}

.sto__helpbody {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sto__steps {
  padding-left: 18px;
  font-size: 13px;
  line-height: 1.6;
}

/* ——— Result ——— */
.sto__result {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.sto__url {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 13px;
}

.sto__url small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.steps {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
  font-size: 13px;
}

.steps li {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--color-ash-gray);
  transition: color 0.2s;
}

.steps li.is-run {
  color: var(--color-ink-black);
}

.steps li.is-ok {
  color: #2c6a3e;
}

.steps li.is-fail {
  color: var(--status-crit);
}

.sto__status {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.sto__status svg {
  flex: none;
  margin-top: 2px;
}

.sto__status.is-ok {
  color: #2c6a3e;
}

.sto__status.is-err {
  color: #a63a29;
}

.sto__status.is-warn {
  color: #a8691a;
}

.is-spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.drop-enter-active,
.drop-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.drop-enter-from,
.drop-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

@container (max-width: 820px) {
  .sto__providers {
    grid-template-columns: minmax(0, 1fr);
  }
}

@container (max-width: 640px) {
  .sto__grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .sto__panel {
    padding: 14px;
  }
}
</style>
