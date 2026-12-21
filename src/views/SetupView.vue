<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, ArrowRight, Check, CircleAlert, FlaskConical } from 'lucide-vue-next'
import KazamiLogo from '@/components/brand/KazamiLogo.vue'
import SetupSummary from '@/components/setup/SetupSummary.vue'
import UiButton from '@/components/ui/UiButton.vue'
import StepWelcome from '@/components/setup/steps/StepWelcome.vue'
import StepOrg from '@/components/setup/steps/StepOrg.vue'
import StepOwner from '@/components/setup/steps/StepOwner.vue'
import StepSignin from '@/components/setup/steps/StepSignin.vue'
import StepMail from '@/components/setup/steps/StepMail.vue'
import StepData from '@/components/setup/steps/StepData.vue'
import StepAi from '@/components/setup/steps/StepAi.vue'
import StepFinish from '@/components/setup/steps/StepFinish.vue'
import { STEPS, useSetup } from '@/composables/useSetup'
import { isConfigured } from '@/data/instance'
import { t } from '@/i18n'

// First setup wizard: steps on the left, form in the center, installation summary on the right.
// The hub opens it until it is set up; in the demo, by a button on the sign-in page (test run).
const setup = useSetup()
const { draft } = setup
const route = useRoute()
const router = useRouter()

const VIEWS = { welcome: StepWelcome, org: StepOrg, owner: StepOwner, signin: StepSignin, mail: StepMail, data: StepData, ai: StepAi, finish: StepFinish }
const test = computed(() => isConfigured() || route.query.test === '1')
const step = computed(() => STEPS[draft.step])
const phase = ref('review') // on the last step: review | applying | done

// Animation direction: forward or back
const dir = ref(1)
const main = ref(null)
watch(
  () => draft.step,
  (to, from) => {
    dir.value = to >= from ? 1 : -1
    nextTick(() => main.value?.scrollTo({ top: 0, behavior: 'smooth' }))
  },
)

// The optional part of a step can be skipped: the button is visible when it is on
const OPTIONAL = {
  signin: () => draft.signin.sso,
  mail: () => draft.mail.enabled,
  data: () => draft.data.backups,
  ai: () => draft.ai.enabled,
}
const canSkip = computed(() => OPTIONAL[step.value]?.() ?? false)

const shake = ref(false)
const invalid = ref(false)
function next() {
  if (setup.next()) return (invalid.value = false)
  invalid.value = true
  shake.value = false
  requestAnimationFrame(() => (shake.value = true))
}
function back() {
  invalid.value = false
  setup.go(draft.step - 1)
}
function jump(i) {
  if (phase.value !== 'review') return
  invalid.value = false
  setup.go(i)
}
watch(() => setup.errors.value, (e) => Object.keys(e).length || (invalid.value = false))

const locked = computed(() => phase.value !== 'review')
</script>

<template>
  <div class="setup" :class="{ 'is-done': phase === 'done' }">
    <!-- Steps -->
    <aside class="setup__rail">
      <KazamiLogo variant="row" class="setup__logo" />
      <nav class="rail" :aria-label="t('setup.stepsAria')" :style="{ '--p': draft.step / (STEPS.length - 1) }">
        <span class="rail__track" aria-hidden="true"><i /></span>
        <button
          v-for="(s, i) in STEPS"
          :key="s"
          type="button"
          class="rail__step"
          :class="{ 'is-done': i < draft.step || phase === 'done', 'is-current': i === draft.step && phase !== 'done', 'is-open': i <= draft.reached && !locked }"
          :disabled="i > draft.reached || locked"
          :aria-current="i === draft.step ? 'step' : undefined"
          :style="{ '--i': i }"
          @click="jump(i)"
        >
          <span class="rail__dot">
            <Transition name="rail-dot" mode="out-in">
              <Check v-if="i < draft.step || phase === 'done'" key="ok" :size="12" :stroke-width="3" />
              <span v-else key="n" class="tnum">{{ i + 1 }}</span>
            </Transition>
          </span>
          <span class="rail__label">{{ t(`setup.steps.${s}`) }}</span>
        </button>
      </nav>
      <div class="rail__foot">
        <p v-if="test" class="rail__test"><FlaskConical :size="14" /><span><b>{{ t('setup.testBadge') }}</b>{{ t('setup.testNote') }}</span></p>
        <RouterLink v-if="test && phase === 'review'" to="/login" class="rail__exit"><ArrowLeft :size="14" />{{ t('setup.exit') }}</RouterLink>
      </div>
    </aside>

    <!-- Form -->
    <main ref="main" class="setup__main">
      <header class="setup__top">
        <KazamiLogo class="setup__top-logo" />
        <span class="setup__top-step">{{ t('setup.stepOf', { n: draft.step + 1, total: STEPS.length }) }} · {{ t(`setup.steps.${step}`) }}</span>
        <span class="setup__top-bar" :style="{ '--p': (draft.step + (phase === 'done' ? 1 : 0)) / STEPS.length }"><i /></span>
      </header>

      <div class="setup__content">
        <Transition :name="dir > 0 ? 'su-fwd' : 'su-back'" mode="out-in">
          <component :is="VIEWS[step]" :key="step" @phase="phase = $event" />
        </Transition>
      </div>

      <footer v-if="phase === 'review'" class="setup__foot">
        <UiButton v-if="draft.step > 0" variant="quiet" @click="back"><ArrowLeft />{{ t('setup.back') }}</UiButton>
        <span class="setup__spacer" />
        <Transition name="su-err">
          <span v-if="invalid" class="setup__err"><CircleAlert :size="14" />{{ t('setup.fixErrors') }}</span>
        </Transition>
        <UiButton v-if="canSkip" variant="quiet" @click="setup.skip()">{{ t('setup.skip') }}</UiButton>
        <UiButton v-if="step !== 'finish'" variant="primary" class="setup__next" :class="{ 'is-shake': shake }" @click="next" @animationend="shake = false">
          {{ t('setup.next') }}<ArrowRight />
        </UiButton>
      </footer>
    </main>

    <!-- Summary -->
    <aside class="setup__side">
      <div class="setup__summary">
        <SetupSummary />
      </div>
    </aside>
  </div>
</template>

<style scoped>
.setup {
  display: grid;
  grid-template-columns: 240px minmax(0, 1fr) minmax(320px, 0.62fr);
  height: 100dvh;
  overflow: hidden;
  background: var(--color-paper-white);
}

/* ——— Steps ——— */
.setup__rail {
  display: flex;
  flex-direction: column;
  gap: 40px;
  min-height: 0;
  padding: 28px 20px 24px 28px;
  overflow-y: auto;
}

.setup__logo {
  height: 28px;
  color: var(--color-ink-black);
  animation: su-rise 0.6s var(--ease-out) both;
}

.rail {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

/* The progress line runs through the centers of the dots and fills from top to bottom */
.rail__track {
  position: absolute;
  top: 20px;
  bottom: 20px;
  left: 20px;
  width: 2px;
  border-radius: 2px;
  background: #e6e6e9;
}

.rail__track i {
  display: block;
  width: 100%;
  height: 100%;
  border-radius: inherit;
  background: var(--color-ink-black);
  transform: scaleY(var(--p));
  transform-origin: top;
  transition: transform 0.5s var(--ease-out);
}

.rail__step {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 40px;
  padding: 0 10px 0 8px;
  border-radius: 12px;
  font-size: 14px;
  text-align: left;
  color: var(--color-ash-gray);
  animation: su-rise 0.5s var(--ease-out) both;
  animation-delay: calc(var(--i) * 0.04s + 0.1s);
  transition: color 0.3s, background 0.2s;
}

.rail__step.is-open {
  color: var(--color-ink-black);
}

.rail__step.is-open:not(.is-current):hover {
  background: var(--hover-bg);
}

.rail__step.is-current {
  font-weight: 500;
  color: var(--color-ink-black);
  background: var(--surface-card-mist);
}

.rail__step:disabled {
  cursor: default;
}

.rail__dot {
  display: grid;
  flex: none;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  font-size: 11.5px;
  font-weight: 400;
  color: var(--color-slate-gray);
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1.5px #dcdce0;
  transition: background 0.3s, color 0.3s, box-shadow 0.3s, transform 0.3s;
}

.rail__step.is-current .rail__dot {
  color: var(--color-ink-black);
  box-shadow: inset 0 0 0 2px var(--color-ink-black);
  transform: scale(1.08);
}

.rail__step.is-done .rail__dot {
  color: #fff;
  background: var(--color-ink-black);
  box-shadow: none;
}

.rail-dot-enter-active {
  transition: opacity 0.15s, transform 0.3s cubic-bezier(0.3, 1.6, 0.5, 1);
}

.rail-dot-leave-active {
  transition: opacity 0.1s;
}

.rail-dot-enter-from {
  opacity: 0;
  transform: scale(0.4);
}

.rail-dot-leave-to {
  opacity: 0;
}

.rail__foot {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-top: auto;
}

.rail__test {
  display: flex;
  gap: 8px;
  padding: 12px;
  border-radius: 14px;
  font-size: 12px;
  line-height: 1.45;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

.rail__test svg {
  flex: none;
  margin-top: 1px;
  color: var(--color-ink-black);
}

.rail__test b {
  display: block;
  margin-bottom: 2px;
  font-weight: 500;
  color: var(--color-ink-black);
}

.rail__exit {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--color-slate-gray);
  transition: color 0.15s, gap 0.2s var(--ease-out);
}

.rail__exit:hover {
  gap: 9px;
  color: var(--color-ink-black);
}

/* ——— Form ——— */
.setup__main {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow-y: auto;
  scrollbar-gutter: stable;
}

.setup__top {
  display: none;
}

.setup__content {
  flex: 1;
  width: 100%;
  max-width: 760px;
  padding: clamp(32px, 7vh, 72px) clamp(20px, 4vw, 56px) 32px;
}

.setup__foot {
  position: sticky;
  bottom: 0;
  z-index: 2;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  width: 100%;
  max-width: 760px;
  padding: 14px clamp(20px, 4vw, 56px) 20px;
  background: linear-gradient(to bottom, rgb(255 255 255 / 0), var(--color-paper-white) 30%);
}

.setup__spacer {
  flex: 1;
}

.setup__foot :deep(.ui-btn) {
  height: 40px;
  padding: 0 18px;
}

.setup__next :deep(svg) {
  transition: transform 0.2s var(--ease-out);
}

.setup__next:hover :deep(svg) {
  transform: translateX(3px);
}

.setup__next.is-shake {
  animation: su-shake 0.45s var(--ease-out);
}

/* The error is a separate line above the buttons, so that they do not jump */
.setup__err {
  display: flex;
  flex-basis: 100%;
  order: -1;
  justify-content: flex-end;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--status-crit);
}

/* ——— Summary ——— */
.setup__side {
  min-height: 0;
  padding: 12px;
}

.setup__summary {
  height: 100%;
  padding: clamp(28px, 3.4vw, 48px);
  overflow-y: auto;
  border-radius: var(--radius-elevatedcards, 24px);
  background: var(--surface-card-mist);
  transition: opacity 0.5s, transform 0.5s var(--ease-out);
}

.setup.is-done .setup__summary {
  opacity: 0.55;
}

/* ——— Responsiveness ——— */
@media (max-width: 1199.98px) {
  .setup {
    grid-template-columns: 220px minmax(0, 1fr);
  }

  .setup__side {
    display: none;
  }
}

@media (max-width: 859.98px) {
  .setup {
    display: block;
    height: auto;
    min-height: 100dvh;
    overflow: visible;
  }

  .setup__rail {
    display: none;
  }

  .setup__main {
    min-height: 100dvh;
    overflow: visible;
  }

  .setup__top {
    position: sticky;
    top: 0;
    z-index: 3;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 6px 12px;
    padding: 14px 20px 0;
    background: var(--color-paper-white);
  }

  .setup__top-logo {
    height: 26px;
    color: var(--color-ink-black);
  }

  .setup__top-step {
    overflow: hidden;
    font-size: 13px;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--color-slate-gray);
  }

  .setup__top-bar {
    grid-column: 1 / -1;
    height: 3px;
    margin: 8px -20px 0;
    background: #ececef;
  }

  .setup__top-bar i {
    display: block;
    height: 100%;
    background: var(--color-ink-black);
    transform: scaleX(var(--p));
    transform-origin: left;
    transition: transform 0.45s var(--ease-out);
  }

  .setup__content {
    padding: 28px 20px 24px;
  }

  .setup__foot {
    padding: 12px 20px calc(16px + env(safe-area-inset-bottom));
  }
}
</style>

<!-- Shared styles of the wizard steps -->
<style>
.su-step {
  display: flex;
  flex-direction: column;
  gap: 22px;
}

.su-step > * {
  animation: su-rise 0.5s var(--ease-out) both;
}

.su-step > :nth-child(2) { animation-delay: 0.05s; }
.su-step > :nth-child(3) { animation-delay: 0.1s; }
.su-step > :nth-child(4) { animation-delay: 0.15s; }
.su-step > :nth-child(5) { animation-delay: 0.2s; }

.su-head h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: clamp(30px, 3.4vw, 40px);
  font-weight: 400;
  line-height: 1.12;
  letter-spacing: -0.6px;
}

.su-head--hero h1 {
  font-size: clamp(34px, 4.2vw, 48px);
}

.su-lead {
  max-width: 620px;
  margin-top: 10px;
  font-size: 15px;
  line-height: 1.55;
  color: var(--color-slate-gray);
}

.su-lead code,
.su-muted code,
.sfield__hint code {
  font-size: 0.92em;
}

.su-muted {
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.su-card {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 20px;
  border-radius: 20px;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.su-card h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 500;
}

.su-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.su-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.su-big {
  height: 46px !important;
  font-size: 16px !important;
}

.su-readonly {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-height: 40px;
  padding: 0 6px 0 12px;
  border-radius: 10px;
  background: var(--surface-card-mist);
}

.su-readonly code {
  overflow: hidden;
  font-size: 12.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.su-chip {
  height: 34px;
  padding: 0 14px;
  border-radius: 9999px;
  font-size: 13px;
  color: var(--color-ink-soft);
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: box-shadow 0.15s, background 0.2s, color 0.2s, transform 0.15s;
}

.su-chip:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.su-chip:active {
  transform: scale(0.96);
}

.su-chip.is-on {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
  box-shadow: none;
}

.su-note,
.su-warn {
  display: flex;
  gap: 8px;
  padding: 12px 14px;
  border-radius: 14px;
  font-size: 13px;
  line-height: 1.5;
}

.su-note svg,
.su-warn svg {
  flex: none;
  margin-top: 2px;
}

.su-note {
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

.su-warn {
  color: #6b4a00;
  background: color-mix(in srgb, var(--status-warn) 14%, transparent);
}

.su-only-narrow {
  display: none;
}

@media (max-width: 1199.98px) {
  .su-only-narrow {
    display: flex;
  }
}

@container (max-width: 560px) {
  .su-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .su-card {
    padding: 16px;
  }
}

@keyframes su-rise {
  from {
    opacity: 0;
    transform: translateY(10px);
  }
}

@keyframes su-spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes su-shake {
  20% { transform: translateX(-5px); }
  45% { transform: translateX(5px); }
  70% { transform: translateX(-3px); }
}

/* Step change: forward slides in from the right, back from the left */
.su-fwd-enter-active,
.su-back-enter-active {
  transition: opacity 0.28s ease, transform 0.42s var(--ease-out);
}

.su-fwd-leave-active,
.su-back-leave-active {
  transition: opacity 0.14s ease, transform 0.18s ease-in;
}

.su-fwd-enter-from,
.su-back-leave-to {
  opacity: 0;
  transform: translateX(28px);
}

.su-fwd-leave-to,
.su-back-enter-from {
  opacity: 0;
  transform: translateX(-28px);
}

/* Expanding the optional part */
.su-reveal-enter-active {
  transition: opacity 0.3s ease 0.05s, transform 0.4s var(--ease-out);
}

.su-reveal-leave-active {
  transition: opacity 0.15s ease, transform 0.2s ease-in;
}

.su-reveal-enter-from,
.su-reveal-leave-to {
  opacity: 0;
  transform: translateY(-8px) scale(0.99);
}

.su-swap-enter-active {
  transition: opacity 0.25s, transform 0.35s var(--ease-out);
}

.su-swap-leave-active {
  transition: opacity 0.12s;
}

.su-swap-enter-from {
  opacity: 0;
  transform: translateY(8px);
}

.su-swap-leave-to {
  opacity: 0;
}

.su-err-enter-active,
.su-err-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.su-err-enter-from,
.su-err-leave-to {
  opacity: 0;
  transform: translateX(6px);
}
</style>
