<script setup>
import { computed } from 'vue'
import { KeyRound, Mail } from 'lucide-vue-next'
import SetupField from '@/components/setup/SetupField.vue'
import SetupTest from '@/components/setup/SetupTest.vue'
import SetupToggle from '@/components/setup/SetupToggle.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import UiTagsInput from '@/components/ui/UiTagsInput.vue'
import { ssoRedirect, useSetup } from '@/composables/useSetup'
import { ENV } from '@/data/instance'
import { systemRoles } from '@/lib/rbac'
import { t } from '@/i18n'

// Sign-in: a password is always there, SSO (OpenID Connect) is optional
const setup = useSetup()
const { draft, secrets, err } = setup
const s = draft.signin

const PROVIDERS = [
  { value: 'keycloak', label: 'Keycloak', issuer: 'https://sso.company.com/realms/main' },
  { value: 'okta', label: 'Okta', issuer: 'https://company.okta.com' },
  { value: 'entra', label: 'Entra ID', issuer: 'https://login.microsoftonline.com/<tenant>/v2.0' },
  { value: 'google', label: 'Google', issuer: 'https://accounts.google.com' },
  { value: 'authentik', label: 'authentik', issuer: 'https://auth.company.com/application/o/kazami/' },
  { value: 'other', label: t('settings.sso.otherOidc'), issuer: 'https://…' },
]
const provider = computed(() => PROVIDERS.find((p) => p.value === s.provider))
// Google has one and the same issuer, so we fill it in right away
function pick(p) {
  s.provider = p.value
  if (p.value === 'google') s.issuer = p.issuer
}
const roleOptions = systemRoles()
  .filter((r) => r.id !== 'owner')
  .map((r) => ({ value: r.id, label: r.name }))
const redirect = ssoRedirect()
</script>

<template>
  <section class="su-step">
    <header class="su-head">
      <h1>{{ t('setup.signin.title') }}</h1>
      <p class="su-lead">{{ t('setup.signin.lead') }}</p>
    </header>

    <div class="su-stack">
      <SetupToggle :icon="Mail" :title="t('setup.signin.password')" :text="t('setup.signin.passwordText')" :locked="t('setup.signin.always')" />
      <SetupToggle v-model="s.sso" :icon="KeyRound" :title="t('setup.signin.sso')" :text="t('setup.signin.ssoText')" />
    </div>

    <UiAutoHeight>
      <Transition name="su-reveal">
        <div v-if="s.sso" class="su-card">
          <SetupField :label="t('setup.signin.provider')" tag="div">
            <div class="providers" role="radiogroup" :aria-label="t('setup.signin.provider')">
              <button
                v-for="p in PROVIDERS"
                :key="p.value"
                type="button"
                role="radio"
                class="su-chip"
                :class="{ 'is-on': s.provider === p.value }"
                :aria-checked="s.provider === p.value"
                @click="pick(p)"
              >
                {{ p.label }}
              </button>
            </div>
          </SetupField>

          <div class="su-grid">
            <SetupField :label="t('setup.signin.issuer')" :error="err('issuer')" wide>
              <input v-model.trim="s.issuer" class="k-input is-mono" :placeholder="provider.issuer" spellcheck="false" autocomplete="off" />
            </SetupField>
            <SetupField :label="t('setup.signin.clientId')" :error="err('clientId')">
              <input v-model.trim="s.clientId" class="k-input is-mono" spellcheck="false" autocomplete="off" />
            </SetupField>
            <SetupField :label="t('setup.signin.secret')" :error="err('secret')">
              <SecretInput v-model="secrets.ssoSecret" :invalid="!!err('secret')" />
            </SetupField>
            <SetupField :label="t('setup.signin.redirect')" tag="div" wide>
              <span class="su-readonly">
                <code>{{ redirect }}</code>
                <UiCopyButton :text="redirect" compact />
              </span>
              <template #hint>
                <i18n-t keypath="setup.signin.redirectHint">
                  <template #env><code>{{ ENV.url }}</code></template>
                </i18n-t>
              </template>
            </SetupField>
            <SetupField :label="t('setup.signin.domains')" :hint="t('setup.signin.domainsHint')" tag="div" wide>
              <UiTagsInput v-model="s.domains" placeholder="company.com" />
            </SetupField>
            <SetupField :label="t('setup.signin.defaultRole')" tag="div">
              <UiSelect v-model="s.defaultRole" :options="roleOptions" />
            </SetupField>
            <div class="jit">
              <UiSwitch v-model="s.jit">{{ t('setup.signin.jit') }}</UiSwitch>
            </div>
            <SetupTest :result="s.test" :label="t('setup.signin.test')" :running="t('setup.signin.testing')" :ok="t('setup.signin.testOk')" @test="setup.testSso()" />
          </div>
        </div>
      </Transition>
    </UiAutoHeight>
  </section>
</template>

<style scoped>
.providers {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.jit {
  display: flex;
  align-items: flex-end;
  padding-bottom: 10px;
}
</style>
