<script setup>
import { computed, onMounted, ref } from 'vue'
import { Info } from 'lucide-vue-next'
import SetupField from '@/components/setup/SetupField.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import { PASSWORD_MIN, strength, useSetup } from '@/composables/useSetup'
import { DEMO } from '@/data/instance'
import { t } from '@/i18n'

// Owner: the first user with full rights
const setup = useSetup()
const { draft, secrets, err } = setup
const owner = draft.owner

const score = computed(() => strength(secrets.password))
const TONES = ['', 'crit', 'warn', 'ok', 'ok']

const nameInput = ref(null)
onMounted(() => nameInput.value?.focus())
</script>

<template>
  <section class="su-step">
    <header class="su-head">
      <h1>{{ t('setup.owner.title') }}</h1>
      <p class="su-lead">{{ t('setup.owner.lead') }}</p>
    </header>

    <div class="su-grid">
      <SetupField :label="t('setup.owner.name')" :error="err('name')">
        <input ref="nameInput" v-model="owner.name" class="k-input" maxlength="80" :placeholder="t('setup.owner.namePh')" autocomplete="name" />
      </SetupField>
      <SetupField :label="t('setup.owner.email')" :error="err('email')">
        <input v-model.trim="owner.email" class="k-input" type="email" placeholder="you@company.com" autocomplete="email" />
      </SetupField>
      <SetupField :label="t('setup.owner.password')" :error="err('password')" :hint="t('setup.owner.passwordHint', { n: PASSWORD_MIN })">
        <SecretInput v-model="secrets.password" :mono="false" autocomplete="new-password" :invalid="!!err('password')" />
      </SetupField>
      <SetupField :label="t('setup.owner.password2')" :error="err('password2')">
        <SecretInput v-model="secrets.password2" :mono="false" autocomplete="new-password" :invalid="!!err('password2')" @enter="setup.next()" />
      </SetupField>

      <div class="meter" :class="`is-${TONES[score]}`" role="status">
        <span class="meter__bars"><i v-for="n in 4" :key="n" :class="{ 'is-on': n <= score }" /></span>
        <Transition name="meter-label" mode="out-in">
          <span :key="score" class="meter__label">{{ t(`setup.owner.strength.${score}`) }}</span>
        </Transition>
      </div>
    </div>

    <p v-if="DEMO" class="su-note"><Info :size="15" />{{ t('setup.owner.demo') }}</p>
  </section>
</template>

<style scoped>
.meter {
  display: flex;
  grid-column: 1 / -1;
  align-items: center;
  gap: 12px;
  margin-top: -4px;
}

.meter__bars {
  display: grid;
  flex: 1;
  grid-template-columns: repeat(4, 1fr);
  gap: 6px;
  max-width: 320px;
}

.meter__bars i {
  position: relative;
  height: 5px;
  overflow: hidden;
  border-radius: 9999px;
  background: var(--line);
}

.meter__bars i::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: inherit;
  background: var(--meter, var(--color-ink-black));
  transform: scaleX(0);
  transform-origin: left;
  transition: transform 0.35s var(--ease-out), background 0.3s;
}

.meter__bars i.is-on::after {
  transform: scaleX(1);
}

.meter__bars i:nth-child(2)::after { transition-delay: 0.04s; }
.meter__bars i:nth-child(3)::after { transition-delay: 0.08s; }
.meter__bars i:nth-child(4)::after { transition-delay: 0.12s; }

.meter.is-crit { --meter: var(--status-crit); }
.meter.is-warn { --meter: var(--status-warn); }
.meter.is-ok { --meter: var(--status-ok); }

.meter__label {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.meter-label-enter-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.meter-label-leave-active {
  transition: opacity 0.1s;
}

.meter-label-enter-from {
  opacity: 0;
  transform: translateY(4px);
}

.meter-label-leave-to {
  opacity: 0;
}
</style>
