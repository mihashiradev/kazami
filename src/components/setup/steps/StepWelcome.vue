<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Check, CircleAlert, KeyRound, Globe, LoaderCircle, PackageCheck, ShieldCheck } from 'lucide-vue-next'
import KazamiMarkDraw from '@/components/brand/KazamiMarkDraw.vue'
import SetupField from '@/components/setup/SetupField.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { useSetup } from '@/composables/useSetup'
import { setupBackend } from '@backend/setup'
import { DEMO, ENV, INSTANCE, SETUP_LOG_CMD } from '@/data/instance'
import { LOCALES, locale, setLocale, t } from '@/i18n'

// Start: what the hub took from the environment, the setup code from the log and the interface language
const setup = useSetup()
const { draft, secrets } = setup

const env = ref(null) // the hub's response: { url, version } → { ok, text }
const ENV_ROWS = computed(() => [
  { id: 'key', icon: KeyRound, label: t('setup.welcome.envKey'), value: ENV.key, ok: true, text: t('setup.welcome.envKeyOk', { bits: INSTANCE.secretKey.bits, fp: INSTANCE.secretKey.fingerprint }) },
  { id: 'url', icon: Globe, label: t('setup.welcome.envUrl'), value: INSTANCE.publicUrl, ...env.value?.url },
  { id: 'version', icon: PackageCheck, label: t('setup.welcome.envVersion'), value: INSTANCE.version, ...env.value?.version },
])

// The rows "pass" one by one; on return to the step they have already passed
const TOTAL = 3
const checked = ref(0)
let timer
onMounted(async () => {
  const answer = setupBackend.environment().catch((e) => ({ url: { ok: false, text: e.text }, version: { ok: true, text: '' } }))
  if (!draft.verified) await new Promise((r) => (timer = setTimeout(r, 900)))
  checked.value = 1
  env.value = await answer
  const tick = () => {
    if (checked.value >= TOTAL) return
    checked.value++
    timer = setTimeout(tick, draft.verified ? 0 : 520)
  }
  tick()
})
onBeforeUnmount(() => clearTimeout(timer))

const verifying = ref(false)
function onCode(e) {
  secrets.code = setup.formatCode(e.target.value)
  e.target.value = secrets.code
}
async function verify() {
  if (draft.verified) return setup.next()
  verifying.value = true
  await setup.verifyCode()
  verifying.value = false
}
const codeError = () => {
  const e = setup.err('code')
  if (!e) return ''
  return secrets.code.replace('-', '').length && secrets.code.replace('-', '').length !== 8 ? t(DEMO ? 'setup.welcome.codeDemo' : 'setup.welcome.codeFormat') : e
}

const envFile = `${ENV.key}=••••••••••••••••••••••••••••••••\n${ENV.url}=${INSTANCE.publicUrl}`
</script>

<template>
  <section class="su-step">
    <header class="su-head su-head--hero">
      <KazamiMarkDraw class="welcome__mark" :delay="0.1" />
      <h1>{{ t('setup.welcome.title') }}</h1>
      <p class="su-lead">{{ t('setup.welcome.lead') }}</p>
    </header>

    <div class="su-card">
      <h2>{{ t('setup.welcome.envTitle') }}</h2>
      <ul class="env">
        <li v-for="(r, i) in ENV_ROWS" :key="r.id" class="env__row" :class="{ 'is-ok': i < checked && r.ok, 'is-warn': i < checked && !r.ok, 'is-run': i === checked }">
          <span class="env__state">
            <Transition name="env-state" mode="out-in">
              <CircleAlert v-if="i < checked && !r.ok" key="warn" :size="14" />
              <Check v-else-if="i < checked" key="ok" :size="14" :stroke-width="2.8" />
              <LoaderCircle v-else-if="i === checked" key="run" :size="14" class="env__spin" />
              <component :is="r.icon" v-else key="idle" :size="14" />
            </Transition>
          </span>
          <span class="env__label">{{ r.label }}</span>
          <code class="env__value">{{ r.value }}</code>
          <Transition name="env-state" mode="out-in">
            <small :key="i < checked ? 'ok' : 'wait'" class="env__note">{{ i < checked ? r.text : i === checked ? t('setup.welcome.envChecking') : '' }}</small>
          </Transition>
        </li>
      </ul>
      <pre class="env__file"><span class="env__file-name">.env</span>{{ envFile }}</pre>
      <p class="su-muted">{{ t('setup.welcome.envHint') }}</p>
    </div>

    <div class="su-card">
      <h2><ShieldCheck :size="16" />{{ t('setup.welcome.codeTitle') }}</h2>
      <p class="su-muted">{{ t('setup.welcome.codeText') }}</p>
      <UiCodeBlock :code="SETUP_LOG_CMD" lang="shell" title="bash" />
      <div class="code">
        <SetupField :label="t('setup.welcome.codeLabel')" :error="codeError()" :hint="draft.verified ? '' : t(DEMO ? 'setup.welcome.codeDemo' : 'setup.welcome.codeAgain')">
          <input
            :value="secrets.code"
            class="k-input is-mono code__input"
            :class="{ 'is-ok': draft.verified }"
            placeholder="XXXX-XXXX"
            autocomplete="off"
            spellcheck="false"
            :readonly="draft.verified"
            maxlength="9"
            @input="onCode"
            @keydown.enter="verify"
          />
        </SetupField>
        <Transition name="env-state" mode="out-in">
          <span v-if="draft.verified" key="ok" class="code__ok"><span class="code__tick"><Check :size="14" :stroke-width="3" /></span>{{ t('setup.welcome.codeOk') }}</span>
          <UiButton v-else key="btn" variant="primary" :disabled="verifying || checked < TOTAL" @click="verify">
            <LoaderCircle v-if="verifying" class="env__spin" />
            {{ t('setup.welcome.verify') }}
          </UiButton>
        </Transition>
      </div>
    </div>

    <div class="lang">
      <span class="su-muted">{{ t('setup.welcome.language') }}</span>
      <UiSegmented :model-value="locale" :options="LOCALES" size="sm" :label="t('setup.welcome.language')" @update:model-value="setLocale" />
    </div>
  </section>
</template>

<style scoped>
.welcome__mark {
  font-size: 56px;
  margin-bottom: 18px;
  color: var(--color-ink-black);
}

.env {
  display: flex;
  flex-direction: column;
}

.env__row {
  display: grid;
  grid-template-columns: 26px minmax(110px, 160px) minmax(0, 1fr);
  grid-template-areas: 'state label value' '. . note';
  align-items: center;
  gap: 2px 12px;
  padding: 10px 0;
  border-top: 1px solid var(--border-hairline);
  opacity: 0.45;
  transition: opacity 0.35s;
}

.env__row:first-child {
  border-top: 0;
}

.env__row.is-ok,
.env__row.is-warn,
.env__row.is-run {
  opacity: 1;
}

.env__state {
  display: grid;
  grid-area: state;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  color: var(--color-slate-gray);
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: background 0.3s, color 0.3s, box-shadow 0.3s;
}

.env__row.is-ok .env__state {
  color: var(--color-paper-white);
  background: var(--status-ok);
  box-shadow: none;
  animation: env-pop 0.45s cubic-bezier(0.3, 1.6, 0.5, 1);
}

.env__row.is-warn .env__state {
  color: var(--status-warn-ink, var(--warn-deep));
  box-shadow: inset 0 0 0 1.5px currentColor;
}

.env__row.is-warn .env__note {
  color: var(--warn-deep);
}

@keyframes env-pop {
  from {
    transform: scale(0.6);
  }
}

.env__label {
  grid-area: label;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.env__value {
  grid-area: value;
  overflow: hidden;
  font-size: 12.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.env__note {
  grid-area: note;
  min-height: 16px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.env__row.is-ok .env__note {
  color: var(--green-ink);
}

.env__spin {
  animation: su-spin 0.9s linear infinite;
}

.env__file {
  position: relative;
  margin: 0;
  padding: 26px 14px 12px;
  overflow-x: auto;
  border-radius: 12px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.7;
  color: var(--color-ink-soft);
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.env__file-name {
  position: absolute;
  top: 7px;
  left: 14px;
  font-size: 11px;
  color: var(--color-ash-gray);
}

.code {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 10px 12px;
}

.code > :first-child {
  flex: 1 1 220px;
}

.code > :last-child {
  margin-top: 25px;
}

.code__input {
  letter-spacing: 2px;
  text-transform: uppercase;
}

.code__input.is-ok {
  box-shadow: inset 0 0 0 1.5px var(--status-ok);
}

.code__ok {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  font-size: 13px;
  color: var(--green-ink);
}

.code__tick {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  color: #fff;
  background: var(--status-ok);
  animation: env-pop 0.5s cubic-bezier(0.3, 1.6, 0.5, 1);
}

.lang {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 14px;
}

.env-state-enter-active {
  transition: opacity 0.2s, transform 0.3s cubic-bezier(0.3, 1.5, 0.5, 1);
}

.env-state-leave-active {
  transition: opacity 0.1s;
}

.env-state-enter-from {
  opacity: 0;
  transform: scale(0.6);
}

.env-state-leave-to {
  opacity: 0;
}

@container (max-width: 520px) {
  .env__row {
    grid-template-columns: 26px minmax(0, 1fr);
    grid-template-areas: 'state label' '. value' '. note';
  }
}
</style>
