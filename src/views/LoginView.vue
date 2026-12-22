<script setup>
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, CircleAlert, LoaderCircle, LogIn, MailCheck, Wand2 } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import KazamiLogo from '@/components/brand/KazamiLogo.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import { useAuth } from '@/composables/useAuth'
import { DEMO, INSTANCE } from '@/data/instance'
import { t } from '@/i18n'
import { nextPage } from '@/lib/next'

// Sign-in: SSO, email and password, second factor code, password recovery.
// The page URL may carry ?org= (whose SSO to offer), ?sso= (why it failed)
// and ?link=1 (first SSO sign-in to an existing account: confirm with the password once).
const auth = useAuth()
const route = useRoute()
const router = useRouter()

const step = ref('password') // password | sso | link | mfa | forgot | sent
const email = ref(auth.lastEmail())
const password = ref('')
const remember = ref(true)
const code = ref('')
const error = ref('')
const ssoHint = ref(false)
const busy = ref(null) // null | password | sso | mfa

const sso = auth.sso
const ssoByEmail = auth.ssoByEmail
const link = ref(null) // { email, orgName }: which account the sign-in is being linked to
const passwordAllowed = auth.passwordAllowed
const org = computed(() => (DEMO ? auth.org.value.name : ''))
const host = computed(() => INSTANCE.publicUrl.replace(/^https?:\/\//, ''))
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

const SSO_FAILURES = ['off', 'provider', 'denied', 'expired', 'email', 'unverified', 'domain', 'noAccount', 'otherAccount', 'disabled', 'ip', 'tooMany', 'internal']

const emailInput = ref(null)
const codeInput = ref(null)
onMounted(() => nextTick(() => emailInput.value?.focus()))
const { org: orgSlug, sso: ssoFailure, link: linkAsked } = route.query
// Could not find out about SSO: password sign-in remains
auth.loadSso(typeof orgSlug === 'string' ? orgSlug : undefined).catch(() => {})
const ssoError = ssoFailure || linkAsked ? t(`auth.sso.err.${SSO_FAILURES.includes(ssoFailure) ? ssoFailure : linkAsked ? 'expired' : 'internal'}`) : ''
if (ssoFailure) error.value = ssoError
if (linkAsked) {
  auth.pendingLink().then(
    (v) => ((link.value = v), (email.value = v.email), (step.value = 'link')),
    () => (error.value = ssoError),
  )
}
// Highlight the password field only if it is the cause
const passwordBad = computed(() => !!error.value && !ssoHint.value && error.value !== ssoError)
// Steps change with animation: focus once the new field is in place
function focusStep(el) {
  el.querySelector('input')?.focus()
}

/** Run a request: the button is busy meanwhile, a refusal goes on a line under the form */
async function run(kind, action) {
  if (busy.value) return
  error.value = ''
  ssoHint.value = false
  busy.value = kind
  try {
    return await action()
  } catch (e) {
    error.value = e.text ?? String(e)
    ssoHint.value = !!e.sso
    // Time for the code ran out, the password is needed again
    if (e.code === 'challenge_expired') (step.value = link.value ? 'link' : 'password'), (password.value = '')
  } finally {
    busy.value = null
  }
}

async function submitPassword() {
  if (!EMAIL.test(email.value.trim())) return (error.value = t('auth.login.errEmail'))
  if (!password.value) return (error.value = t('auth.login.errPassword'))
  const r = await run('password', () => auth.login({ email: email.value.trim(), password: password.value, remember: remember.value }))
  if (!r) return
  if (!r.mfa) return enter()
  step.value = 'mfa'
  code.value = ''
}

// Six digits from the app or a backup code like xxxx-xxxx
async function submitCode() {
  const v = code.value.trim()
  if (!/^\d{6}$/.test(v) && !/^[a-z0-9]{4}-?[a-z0-9]{4}$/i.test(v)) return (error.value = t('auth.login.errCode'))
  if (await run('mfa', () => auth.confirmLogin(v).then(() => true))) enter()
}
function onCodeInput() {
  code.value = code.value.replace(/\s/g, '')
  if (/^\d{6}$/.test(code.value)) submitCode()
}

async function signInSso() {
  if (await run('sso', () => auth.loginSso(email.value, remember.value, nextPage(route.query)).then(() => true))) enter()
}
// Several organizations have SSO: the email domain will find the provider
async function findSso() {
  if (!EMAIL.test(email.value.trim())) return step.value === 'sso' ? (error.value = t('auth.login.errEmail')) : (step.value = 'sso')
  await run('sso', async () => {
    await auth.findSso(email.value.trim())
    await auth.loginSso(email.value, remember.value, nextPage(route.query))
  })
}

function enter() {
  router.replace(nextPage(route.query) || auth.profile.value.prefs.startPage || '/')
}

async function sendReset() {
  if (!EMAIL.test(email.value.trim())) return (error.value = t('auth.login.errResetEmail'))
  if (await run('password', () => auth.forgotPassword(email.value.trim()).then(() => true))) step.value = 'sent'
}
function back() {
  step.value = link.value && step.value === 'mfa' ? 'link' : 'password'
  error.value = ''
  password.value = ''
}

// ——— Right half: an abstract field of tiles ———
// A grid like the host map: a wave slowly passes over it, a couple of tiles are softly lit.
// All in CSS, no timers; with "reduce motion" the field stands still.
const COLS = 12
const ROWS = 7
const ORIGIN = [COLS - 1, ROWS - 1] // the wave comes from the bottom right corner
const ACCENT = new Set(['3:2', '8:4']) // calm "alive" tiles
const cells = Array.from({ length: COLS * ROWS }, (_, i) => {
  const c = i % COLS
  const r = Math.floor(i / COLS)
  const d = Math.hypot(c - ORIGIN[0], r - ORIGIN[1])
  return { i, delay: `${(d * 0.18).toFixed(2)}s`, accent: ACCENT.has(`${c}:${r}`) }
})
</script>

<template>
  <div class="login">
    <main class="login__side">
      <div class="login__brand">
        <KazamiLogo variant="row" class="login__logo" />
      </div>

      <div class="login__box">
        <Transition name="step" mode="out-in" @after-enter="focusStep">
          <!-- Email and password -->
          <section v-if="step === 'password'" key="password" class="form">
            <header>
              <h1>{{ t('auth.login.title') }}</h1>
              <p>{{ [org, host].filter(Boolean).join(' · ') }}</p>
            </header>

            <UiButton v-if="sso" variant="primary" class="form__wide" :class="{ 'is-hinted': ssoHint }" :disabled="!!busy" @click="signInSso">
              <LoaderCircle v-if="busy === 'sso'" class="is-spin" />
              <LogIn v-else />
              {{ busy === 'sso' ? t('auth.login.ssoRedirect', { provider: sso.label }) : t('auth.login.ssoSignIn', { provider: sso.label }) }}
            </UiButton>

            <UiButton v-else-if="ssoByEmail" variant="ghost" class="form__wide" :class="{ 'is-hinted': ssoHint }" :disabled="!!busy" @click="findSso">
              <LoaderCircle v-if="busy === 'sso'" class="is-spin" />
              <LogIn v-else />
              {{ t('auth.login.ssoSignIn', { provider: t('auth.sso.generic') }) }}
            </UiButton>

            <template v-if="passwordAllowed">
              <div v-if="sso || ssoByEmail" class="form__or"><span>{{ t('auth.login.or') }}</span></div>
              <label class="k-field">
                <span>{{ t('auth.login.email') }}</span>
                <input
                  ref="emailInput"
                  v-model.trim="email"
                  class="k-input"
                  type="email"
                  autocomplete="username"
                  :placeholder="t('auth.login.emailPlaceholder')"
                  @keydown.enter="submitPassword"
                />
              </label>
              <label class="k-field">
                <span class="form__label">{{ t('auth.login.password') }} <button v-if="INSTANCE.passwordReset" type="button" class="form__link" @click="(step = 'forgot'), (error = '')">{{ t('auth.login.forgot') }}</button></span>
                <SecretInput v-model="password" :mono="false" autocomplete="current-password" :invalid="passwordBad" @enter="submitPassword" />
              </label>
              <label class="form__remember">
                <input v-model="remember" type="checkbox" />
                <span>{{ t('auth.login.remember') }}</span>
              </label>
              <UiButton :variant="sso ? 'ghost' : 'primary'" class="form__wide" :disabled="!!busy" @click="submitPassword">
                <LoaderCircle v-if="busy === 'password'" class="is-spin" />
                {{ t('auth.login.signIn') }}
              </UiButton>
            </template>
            <p v-else class="form__note">{{ t('auth.login.passwordDisabled') }}</p>
          </section>

          <!-- Email, to find the provider -->
          <section v-else-if="step === 'sso'" key="sso" class="form">
            <button type="button" class="form__back" @click="back"><ArrowLeft :size="15" />{{ t('common.back') }}</button>
            <header>
              <h1>{{ t('auth.sso.title') }}</h1>
              <p>{{ t('auth.sso.text') }}</p>
            </header>
            <label class="k-field">
              <span>{{ t('auth.login.email') }}</span>
              <input v-model.trim="email" class="k-input" type="email" autocomplete="username" :placeholder="t('auth.login.emailPlaceholder')" @keydown.enter="findSso" />
            </label>
            <UiButton variant="primary" class="form__wide" :disabled="!!busy" @click="findSso">
              <LoaderCircle v-if="busy === 'sso'" class="is-spin" />
              {{ t('auth.sso.next') }}
            </UiButton>
          </section>

          <!-- First SSO sign-in to an existing account -->
          <section v-else-if="step === 'link'" key="link" class="form">
            <button type="button" class="form__back" @click="(link = null), auth.forgetLink(), back()"><ArrowLeft :size="15" />{{ t('common.back') }}</button>
            <header>
              <h1>{{ t('auth.sso.linkTitle') }}</h1>
              <p>{{ t('auth.sso.linkText', { org: link.orgName, email: link.email }) }}</p>
            </header>
            <input type="email" :value="link.email" autocomplete="username" hidden readonly />
            <label class="k-field">
              <span>{{ t('auth.login.password') }}</span>
              <SecretInput v-model="password" :mono="false" autocomplete="current-password" :invalid="!!error" @enter="submitPassword" />
            </label>
            <UiButton variant="primary" class="form__wide" :disabled="!!busy" @click="submitPassword">
              <LoaderCircle v-if="busy === 'password'" class="is-spin" />
              {{ t('auth.sso.linkConfirm') }}
            </UiButton>
          </section>

          <!-- Second factor -->
          <section v-else-if="step === 'mfa'" key="mfa" class="form">
            <button type="button" class="form__back" @click="back"><ArrowLeft :size="15" />{{ t('common.back') }}</button>
            <header>
              <h1>{{ t('auth.login.mfaTitle') }}</h1>
              <p>{{ t('auth.login.mfaText', { email }) }}</p>
            </header>
            <input
              ref="codeInput"
              v-model="code"
              class="k-input form__code tnum"
              autocomplete="one-time-code"
              autocapitalize="off"
              spellcheck="false"
              placeholder="000000"
              maxlength="9"
              :aria-label="t('auth.login.mfaCode')"
              @input="onCodeInput"
              @keydown.enter="submitCode"
            />
            <UiButton variant="primary" class="form__wide" :disabled="!!busy" @click="submitCode">
              <LoaderCircle v-if="busy === 'mfa'" class="is-spin" />
              {{ t('auth.login.confirm') }}
            </UiButton>
            <p class="form__note">{{ t('auth.login.mfaHelp') }}</p>
          </section>

          <!-- Recovery -->
          <section v-else-if="step === 'forgot'" key="forgot" class="form">
            <button type="button" class="form__back" @click="back"><ArrowLeft :size="15" />{{ t('common.back') }}</button>
            <header>
              <h1>{{ t('auth.login.resetTitle') }}</h1>
              <p>{{ t('auth.login.resetText') }}</p>
            </header>
            <label class="k-field">
              <span>{{ t('auth.login.email') }}</span>
              <input v-model.trim="email" class="k-input" type="email" autocomplete="username" @keydown.enter="sendReset" />
            </label>
            <UiButton variant="primary" class="form__wide" :disabled="!!busy" @click="sendReset">
              <LoaderCircle v-if="busy" class="is-spin" />
              {{ t('auth.login.sendLink') }}
            </UiButton>
          </section>

          <section v-else key="sent" class="form">
            <MailCheck :size="28" class="form__sent" />
            <header>
              <h1>{{ t('auth.login.sentTitle') }}</h1>
              <p>{{ t('auth.login.sentText', { email }) }}</p>
            </header>
            <UiButton variant="ghost" class="form__wide" @click="back">{{ t('auth.login.backToSignIn') }}</UiButton>
          </section>
        </Transition>

        <Transition name="err">
          <p v-if="error" class="form__err" role="alert"><CircleAlert :size="15" />{{ error }}</p>
        </Transition>
      </div>

      <!-- Demo: take a look at the first setup wizard -->
      <RouterLink v-if="DEMO" :to="{ path: '/setup', query: { test: '1' } }" class="login__setup">
        <Wand2 :size="15" />
        <span>{{ t('setup.loginButton') }}</span>
        <small>{{ t('setup.loginHint') }}</small>
      </RouterLink>

      <footer v-if="DEMO" class="login__foot">
        <span>{{ t('auth.login.demo') }}</span>
        <span>{{ t('auth.login.demoUsers', { owner: 'danil@kazami.local', sso: 'igor@kazami.local' }) }}</span>
      </footer>
    </main>

    <aside class="login__art" aria-hidden="true">
      <div class="art">
        <p class="art__quote">{{ t('auth.login.quote1') }}<br />{{ t('auth.login.quote2') }}</p>
        <div class="art__field">
          <span v-for="c in cells" :key="c.i" :class="{ 'is-accent': c.accent }" :style="{ '--d': c.delay }" />
        </div>
        <ul class="art__facts">
          <li><b>{{ t('auth.login.factAgent') }}</b> {{ t('auth.login.factAgentText') }}</li>
          <li><b>OTLP</b> {{ t('auth.login.factOtlpText') }}</li>
          <li><b>{{ t('auth.login.factAlerts') }}</b> {{ t('auth.login.factAlertsText') }}</li>
        </ul>
      </div>
    </aside>
  </div>
</template>

<style scoped>
.login {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr);
  min-height: 100%;
  background: var(--color-paper-white);
}

.login__side {
  display: flex;
  flex-direction: column;
  min-height: 100dvh;
  padding: 28px clamp(24px, 5vw, 72px);
}

.login__brand {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 15px;
  font-weight: 500;
}

.login__logo {
  height: 30px;
  color: var(--color-ink-black);
}

.login__box {
  display: flex;
  flex: 1;
  flex-direction: column;
  justify-content: center;
  gap: 14px;
  width: 100%;
  max-width: 380px;
  margin: 0 auto;
  padding: 40px 0;
}

.form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.form header {
  margin-bottom: 8px;
}

.form h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 34px;
  font-weight: 400;
  letter-spacing: -0.5px;
}

.form header p {
  margin-top: 6px;
  font-size: 14px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.form__wide {
  justify-content: center;
  width: 100%;
  height: 42px;
}

.form__wide.is-hinted {
  animation: nudge 0.5s var(--ease-out);
}

@keyframes nudge {
  30% {
    transform: translateX(-4px);
  }

  60% {
    transform: translateX(4px);
  }
}

.form__or {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 12.5px;
  color: var(--color-ash-gray);
}

.form__or::before,
.form__or::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--border-hairline);
}

.form .k-input {
  height: 42px;
}

.form__label {
  display: flex !important;
  justify-content: space-between;
}

.form__link {
  font-size: 12.5px;
  color: var(--color-slate-gray);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.form__link:hover {
  color: var(--color-ink-black);
}

.form__remember {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--color-slate-gray);
  cursor: pointer;
}

.form__remember input {
  width: 15px;
  height: 15px;
  accent-color: var(--color-ink-black);
}

.form__back {
  display: inline-flex;
  align-self: flex-start;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 8px;
  margin-left: -8px;
  border-radius: 8px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.form__back:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.form__code {
  height: 56px !important;
  font-size: 24px;
  letter-spacing: 8px;
  text-align: center;
}

.form__note {
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.form__sent {
  color: var(--status-ok);
}

.form__err {
  display: flex;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--crit-deep);
  background: color-mix(in srgb, var(--status-crit) 10%, transparent);
}

.form__err svg {
  flex: none;
  margin-top: 1px;
}

.login__setup {
  display: flex;
  flex-wrap: nowrap;
  white-space: nowrap;
  align-items: center;
  justify-content: center;
  gap: 4px 8px;
  align-self: center;
  margin-bottom: 14px;
  padding: 9px 16px;
  border-radius: 9999px;
  font-size: 13px;
  color: var(--color-ink-black);
  outline: 1px dashed var(--color-smoke-gray);
  outline-offset: -1px;
  transition: background 0.2s, outline-color 0.2s;
}

.login__setup:hover {
  outline-color: var(--color-ink-black);
  background: var(--hover-bg);
}

.login__setup small {
  font-size: 12px;
  color: var(--color-ash-gray);
}

@media (max-width: 420px) {
  .login__setup small {
    display: none;
  }
}

.login__foot {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 2px 8px;
  font-size: 12px;
  text-align: center;
  color: var(--color-ash-gray);
}

.is-spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.step-enter-active {
  transition: opacity 0.22s ease, transform 0.3s var(--ease-out);
}

.step-leave-active {
  transition: opacity 0.12s ease;
}

.step-enter-from {
  opacity: 0;
  transform: translateX(10px);
}

.step-leave-to {
  opacity: 0;
}

.err-enter-active,
.err-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.err-enter-from,
.err-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

/* ——— Right half ——— */
.login__art {
  padding: 12px;
}

.art {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  height: 100%;
  min-height: calc(100dvh - 24px);
  padding: clamp(32px, 5vw, 72px);
  overflow: hidden;
  border-radius: var(--radius-elevatedcards, 24px);
  background: var(--surface-card-mist);
}

.art__quote {
  max-width: 520px;
  animation: rise 0.9s var(--ease-out) both;
  font-family: Georgia, ui-serif, serif;
  font-size: clamp(30px, 3vw, 48px);
  line-height: 1.15;
  letter-spacing: -0.5px;
}

/* Field of tiles: a grid like on the host map, a wave slowly moves over it */
.art__field {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  gap: clamp(6px, 0.9vw, 12px);
  width: 100%;
  max-width: 640px;
  margin: auto 0;
  mask-image: radial-gradient(120% 120% at 100% 100%, #000 45%, transparent 100%);
}

.art__field span {
  aspect-ratio: 1;
  border-radius: 28%;
  background: var(--color-ink-black);
  opacity: 0.05;
  animation: wave 6s ease-in-out infinite;
  animation-delay: calc(var(--d) - 6s);
}

.art__field span.is-accent {
  background: var(--series-1);
  opacity: 0.55;
  animation: glow 3.2s ease-in-out infinite;
}

@keyframes wave {
  0%,
  70%,
  100% {
    opacity: 0.05;
    transform: scale(1);
  }
  35% {
    opacity: 0.16;
    transform: scale(0.86);
  }
}

@keyframes glow {
  50% {
    opacity: 0.25;
  }
}

@keyframes rise {
  from {
    opacity: 0;
    transform: translateY(10px);
  }
}

.art__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 28px;
  font-size: 14px;
  color: var(--color-slate-gray);
}

.art__facts li {
  animation: rise 0.6s var(--ease-out) both;
}

.art__facts li:nth-child(1) { animation-delay: 0.5s; }
.art__facts li:nth-child(2) { animation-delay: 0.6s; }
.art__facts li:nth-child(3) { animation-delay: 0.7s; }

.art__facts b {
  font-weight: 500;
  color: var(--color-ink-black);
}

@media (prefers-reduced-motion: reduce) {
  .art *,
  .art *::after {
    animation: none !important;
    transition: none !important;
  }
}

@media (max-width: 1023.98px) {
  .login {
    grid-template-columns: minmax(0, 1fr);
  }

  .login__art {
    display: none;
  }
}

@media (max-width: 639.98px) {
  .login__side {
    padding: 20px 18px;
  }

  .form h1 {
    font-size: 30px;
  }
}
</style>
