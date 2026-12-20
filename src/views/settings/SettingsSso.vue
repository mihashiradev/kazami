<script setup>
import { computed, ref } from 'vue'
import { CircleAlert, CircleCheck, LoaderCircle, Plus, Trash2 } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import UiTagsInput from '@/components/ui/UiTagsInput.vue'
import { tr, useSettings } from '@/composables/useSettings'
import { t } from '@/i18n'
import { stamp } from '@/lib/time'

// SSO sign-in: OIDC or SAML, creating users on first sign-in,
// mapping of IdP groups to Kazami roles
const st = useSettings()
const sso = st.state.sso
const o = sso.oidc

const PROVIDERS = [
  { value: 'keycloak', label: 'Keycloak', issuer: 'https://sso.company.ru/realms/main', groups: 'groups' },
  { value: 'okta', label: 'Okta', issuer: 'https://company.okta.com', groups: 'groups' },
  { value: 'entra', label: 'Microsoft Entra ID', issuer: 'https://login.microsoftonline.com/<tenant>/v2.0', groups: 'groups' },
  { value: 'google', label: 'Google Workspace', issuer: 'https://accounts.google.com', groups: '' },
  { value: 'authentik', label: 'authentik', issuer: 'https://auth.company.ru/application/o/kazami/', groups: 'groups' },
  { value: 'other', label: t('settings.sso.otherOidc'), issuer: 'https://…', groups: 'groups' },
]
const provider = computed(() => PROVIDERS.find((p) => p.value === sso.provider) ?? PROVIDERS.at(-1))
const protocolOptions = [
  { value: 'oidc', label: 'OpenID Connect' },
  { value: 'saml', label: 'SAML 2.0' },
]
const base = computed(() => st.state.org.publicUrl.replace(/\/$/, ''))
const redirectUri = computed(() => `${base.value}/auth/oidc/callback`)
const acsUrl = computed(() => `${base.value}/auth/saml/acs`)

// ——— Secret: entered anew, stored on the hub ———
const editingSecret = ref(!o.secret)
const secret = ref('')
function saveSecret() {
  if (secret.value.trim().length < 8) return
  st.setSsoSecret(secret.value.trim())
  secret.value = ''
  editingSecret.value = false
}
const monthsAgo = (ms) => {
  const d = Math.round((Date.now() - ms) / 86400000)
  return d < 1 ? t('settings.today') : d < 31 ? t('settings.daysAgo', { n: d }) : t('settings.sso.monthsAgo', { n: Math.round(d / 30) })
}

// ——— Test ———
const testing = ref(false)
function test() {
  testing.value = true
  setTimeout(() => {
    st.testSso()
    testing.value = false
  }, 1300)
}

const roleOptions = computed(() => st.state.roles.filter((r) => r.id !== 'owner').map((r) => ({ value: r.id, label: r.name })))
const enforceRisk = computed(() => sso.enforce && !sso.lastTest?.ok)
</script>

<template>
  <div class="spage">
    <SettingsSection :title="t('settings.sso.title')" :description="t('settings.sso.description')">
      <template #actions>
        <UiSwitch v-model="sso.enabled">{{ sso.enabled ? t('settings.on') : t('settings.off') }}</UiSwitch>
      </template>

      <template v-if="sso.enabled">
        <div class="sso__status" :class="testing ? 'is-wait' : sso.lastTest?.ok ? 'is-ok' : 'is-err'">
          <LoaderCircle v-if="testing" :size="16" class="is-spin" />
          <CircleCheck v-else-if="sso.lastTest?.ok" :size="16" />
          <CircleAlert v-else :size="16" />
          <span v-if="testing">{{ t('settings.sso.testing') }}</span>
          <span v-else-if="sso.lastTest?.ok">{{ t('settings.sso.works', { when: stamp(sso.lastTest.at), by: sso.lastTest.by }) }}</span>
          <span v-else-if="sso.lastTest">{{ t('settings.sso.error', { error: tr(sso.lastTest.error) }) }}</span>
          <span v-else>{{ t('settings.sso.notTested') }}</span>
          <UiButton variant="ghost" size="sm" :disabled="testing" @click="test">{{ t('settings.check') }}</UiButton>
        </div>

        <div>
          <SettingRow :label="t('settings.sso.protocol')">
            <UiSegmented v-model="sso.protocol" :options="protocolOptions" size="sm" :label="t('settings.sso.protocol')" />
          </SettingRow>

          <template v-if="sso.protocol === 'oidc'">
            <SettingRow :label="t('settings.sso.provider')" :hint="t('settings.sso.providerHint')">
              <UiSelect v-model="sso.provider" :options="PROVIDERS" />
            </SettingRow>
            <SettingRow label="Issuer URL" :hint="t('settings.sso.issuerHint')" wide>
              <input v-model.trim="o.issuer" class="k-input is-mono" :placeholder="provider.issuer" />
            </SettingRow>
            <SettingRow label="Client ID" wide>
              <input v-model.trim="o.clientId" class="k-input is-mono" placeholder="kazami-hub" />
            </SettingRow>
            <SettingRow label="Client secret" :hint="t('settings.sso.secretHint')" wide>
              <div v-if="!editingSecret && o.secret" class="spage__inline">
                <code>••••••••{{ o.secret.last4 }}</code>
                <small class="spage__muted">{{ t('settings.setAgo', { ago: monthsAgo(o.secret.setAt) }) }}</small>
                <UiButton variant="quiet" size="sm" @click="editingSecret = true">{{ t('settings.replace') }}</UiButton>
              </div>
              <div v-else class="spage__inline sso__secret">
                <SecretInput v-model="secret" :placeholder="t('settings.sso.secretPlaceholder')" @enter="saveSecret" />
                <UiButton variant="primary" size="sm" :disabled="secret.trim().length < 8" @click="saveSecret">{{ t('common.save') }}</UiButton>
                <UiButton v-if="o.secret" variant="quiet" size="sm" @click="(editingSecret = false), (secret = '')">{{ t('common.cancel') }}</UiButton>
              </div>
            </SettingRow>
            <SettingRow label="Redirect URI" :hint="t('settings.sso.redirectHint')" wide>
              <span class="spage__inline"><code>{{ redirectUri }}</code><UiCopyButton :text="redirectUri" compact /></span>
            </SettingRow>
            <SettingRow label="Scopes" wide>
              <UiTagsInput v-model="o.scopes" :placeholder="t('settings.sso.scopesPlaceholder')" />
            </SettingRow>
            <SettingRow :label="t('settings.sso.claims')" :hint="t('settings.sso.claimsHint')" wide>
              <div class="sso__claims">
                <label><span>{{ t('settings.sso.claimEmail') }}</span><input v-model.trim="o.claimEmail" class="k-input is-mono" /></label>
                <label><span>{{ t('settings.sso.claimName') }}</span><input v-model.trim="o.claimName" class="k-input is-mono" /></label>
                <label><span>{{ t('settings.sso.claimGroups') }}</span><input v-model.trim="o.claimGroups" class="k-input is-mono" :placeholder="provider.groups || t('settings.sso.noGroups')" /></label>
              </div>
            </SettingRow>
          </template>

          <template v-else>
            <SettingRow :label="t('settings.sso.metadata')" :hint="t('settings.sso.metadataHint')" wide>
              <input v-model.trim="sso.saml.metadataUrl" class="k-input is-mono" placeholder="https://idp.company.ru/saml/metadata" />
            </SettingRow>
            <SettingRow label="Entity ID (SP)" wide>
              <span class="spage__inline"><code>{{ sso.saml.entityId }}</code><UiCopyButton :text="sso.saml.entityId" compact /></span>
            </SettingRow>
            <SettingRow label="ACS URL" :hint="t('settings.sso.acsHint')" wide>
              <span class="spage__inline"><code>{{ acsUrl }}</code><UiCopyButton :text="acsUrl" compact /></span>
            </SettingRow>
            <SettingRow :label="t('settings.sso.fingerprint')" :hint="t('settings.sso.fingerprintHint')" wide>
              <input v-model.trim="sso.saml.fingerprint" class="k-input is-mono" placeholder="AB:CD:…" />
            </SettingRow>
          </template>
        </div>
      </template>
    </SettingsSection>

    <template v-if="sso.enabled">
      <SettingsSection :title="t('settings.sso.usersTitle')">
        <div>
          <SettingRow :label="t('settings.sso.jit')" :hint="t('settings.sso.jitHint')">
            <UiSwitch v-model="sso.jit" />
          </SettingRow>
          <SettingRow v-if="sso.jit" :label="t('settings.sso.defaultRole')" :hint="t('settings.sso.defaultRoleHint')">
            <UiSelect v-model="sso.defaultRole" :options="roleOptions" />
          </SettingRow>
          <SettingRow :label="t('settings.sso.domains')" :hint="t('settings.sso.domainsHint')" wide>
            <UiTagsInput v-model="sso.domains" :placeholder="t('settings.sso.domainsPlaceholder')" />
          </SettingRow>
          <SettingRow :label="t('settings.sso.enforce')" :hint="t('settings.sso.enforceHint')">
            <UiSwitch v-model="sso.enforce" />
          </SettingRow>
        </div>
        <p v-if="enforceRisk" class="sso__warn">
          <CircleAlert :size="15" />{{ t('settings.sso.enforceRisk') }}
        </p>
      </SettingsSection>

      <SettingsSection
        :title="t('settings.sso.mappingsTitle')"
        :description="t('settings.sso.mappingsDescription')"
      >
        <template #actions>
          <UiButton variant="ghost" size="sm" @click="st.addMapping()"><Plus />{{ t('settings.sso.addGroup') }}</UiButton>
        </template>
        <ul v-if="sso.mappings.length" class="spage__list">
          <li v-for="m in sso.mappings" :key="m.id" class="map">
            <input v-model.trim="m.group" class="k-input is-mono" :placeholder="t('settings.sso.groupPlaceholder')" />
            <span class="map__arrow">→</span>
            <UiSelect v-model="m.role" :options="roleOptions" />
            <UiButton variant="quiet" size="sm" icon-only :title="t('common.remove')" @click="st.removeMapping(m)"><Trash2 /></UiButton>
          </li>
        </ul>
        <p v-else class="spage__muted">{{ t('settings.sso.noMappings') }}</p>
      </SettingsSection>
    </template>
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.sso__status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 10px;
  padding: 10px 10px 10px 14px;
  border-radius: 12px;
  font-size: 13px;
  background: var(--color-paper-white);
}

.sso__status > span {
  flex: 1 1 240px;
}

.sso__status.is-ok svg {
  color: var(--status-ok);
}

.sso__status.is-err {
  color: #a63a29;
}

.sso__status.is-wait svg {
  color: var(--color-slate-gray);
}

.sso__secret {
  flex-wrap: nowrap;
}

.sso__secret .secret {
  flex: 1;
}

.sso__claims {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.sso__claims label {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.sso__claims span {
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.sso__warn {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: #a63a29;
}

.map {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(150px, 0.8fr) auto;
  align-items: center;
  gap: 10px;
  padding: 8px 8px 8px 12px;
}

.map .k-input {
  background: var(--surface-card-mist) !important;
}

.map__arrow {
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

@container (max-width: 560px) {
  .sso__claims {
    grid-template-columns: minmax(0, 1fr);
  }

  .sso__secret {
    flex-wrap: wrap;
  }

  .map {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .map__arrow {
    display: none;
  }
}
</style>
