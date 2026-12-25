<script setup>
import { computed, onUnmounted, ref } from 'vue'
import { CircleAlert, CircleCheck, LoaderCircle, LogIn, Plus, Trash2 } from 'lucide-vue-next'
import { useSso } from '@backend/sso'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import UiTagsInput from '@/components/ui/UiTagsInput.vue'
import { useAction, useLoad } from '@/composables/useAction'
import { SSO_PROVIDERS } from '@/lib/ssoProviders'
import { vColumns } from '@/lib/columns'
import { t } from '@/i18n'
import { stamp } from '@/lib/time'

// SSO sign-in: OIDC or SAML, creating users on first sign-in,
// mapping provider groups to Kazami roles
const sso = useSso()
const { form, errors, error, canEdit, secret, lastTest, hub, testLogin } = sso
const { ready, failed } = useLoad(sso.load)
onUnmounted(sso.watchTest())

const provider = computed(() => SSO_PROVIDERS.find((p) => p.value === form.provider) ?? SSO_PROVIDERS.at(-1))
const protocolOptions = [
  { value: 'oidc', label: 'OpenID Connect' },
  { value: 'saml', label: 'SAML 2.0' },
]
// Show a refusal at the field; if there is no field, on a line at the top
const topError = computed(() => (Object.keys(errors.value).length ? '' : error.value))

// ——— Secret: entered anew, stored on the hub ———
const replacing = ref(false)
const draft = ref('')
const { busy, error: secretError, run } = useAction()
async function saveSecret() {
  if (!draft.value.trim() || !(await run(() => sso.setSecret(draft.value.trim())))) return
  draft.value = ''
  replacing.value = false
}
const monthsAgo = (ms) => {
  const d = Math.round((Date.now() - ms) / 86400000)
  return d < 1 ? t('settings.today') : d < 31 ? t('settings.daysAgo', { n: d }) : t('settings.sso.monthsAgo', { n: Math.round(d / 30) })
}

const { busy: testing, error: testError, run: check } = useAction()

// The role list is not available to everyone who sees this page: show the selected ones in any case
const roleOptions = computed(() => {
  const known = sso.roles.value.map((r) => ({ value: r.id, label: r.name }))
  const used = [form.defaultRole, ...form.mappings.map((m) => m.role)].filter((id) => id && !known.some((r) => r.value === id))
  return [...known, ...[...new Set(used)].map((id) => ({ value: id, label: sso.roleName(id) }))]
})
const enforceRisk = computed(() => form.enforce && !lastTest.value?.ok)
</script>

<template>
  <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
  <div v-else-if="ready" v-columns="1240" class="spage">
    <p v-if="!canEdit" class="spage__muted is-full">{{ t('settings.sso.adminOnly') }}</p>
    <p v-if="topError" class="spage__err is-full" role="alert">{{ topError }}</p>
    <SettingsSection :title="t('settings.sso.title')" :description="t('settings.sso.description')">
      <template #actions>
        <UiSwitch v-model="form.enabled" :disabled="!canEdit">{{ form.enabled ? t('settings.on') : t('settings.off') }}</UiSwitch>
      </template>
      <p v-if="errors.enabled" class="spage__err" role="alert">{{ errors.enabled }}</p>

      <template v-if="form.enabled">
        <div class="sso__status" :class="testing ? 'is-wait' : lastTest?.ok ? 'is-ok' : 'is-err'">
          <LoaderCircle v-if="testing" :size="16" class="is-spin" />
          <CircleCheck v-else-if="lastTest?.ok" :size="16" />
          <CircleAlert v-else :size="16" />
          <span v-if="testing">{{ t('settings.sso.testing') }}</span>
          <span v-else-if="lastTest?.ok">{{ t('settings.sso.works', { when: stamp(lastTest.at), by: lastTest.by }) }}</span>
          <span v-else-if="lastTest">{{ t('settings.sso.error', { error: lastTest.error }) }}</span>
          <span v-else>{{ t('settings.sso.notTested') }}</span>
          <template v-if="canEdit">
            <UiButton v-if="testLogin" variant="quiet" size="sm" :title="t('settings.sso.testLoginHint')" :disabled="testing" @click="check(testLogin)">
              <LogIn />{{ t('settings.sso.testLogin') }}
            </UiButton>
            <UiButton variant="ghost" size="sm" :disabled="testing" @click="check(sso.test)">{{ t('settings.check') }}</UiButton>
          </template>
        </div>
        <p v-if="lastTest?.email" class="spage__muted">
          {{ t('settings.sso.testGot', { email: lastTest.email, groups: lastTest.groups?.join(', ') || '—', role: lastTest.role ? sso.roleName(lastTest.role) : '—' }) }}
        </p>
        <p v-if="testError" class="spage__err" role="alert">{{ testError }}</p>

        <fieldset class="plain" :disabled="!canEdit">
          <SettingRow :label="t('settings.sso.protocol')" :hint="hub.samlAvailable ? '' : t('settings.sso.samlHttps')">
            <UiSegmented v-model="form.protocol" :options="protocolOptions" size="sm" :label="t('settings.sso.protocol')" />
            <small v-if="errors.protocol" class="spage__err">{{ errors.protocol }}</small>
          </SettingRow>

          <template v-if="form.protocol === 'oidc'">
            <SettingRow :label="t('settings.sso.provider')" :hint="t('settings.sso.providerHint')">
              <UiSelect v-model="form.provider" :options="SSO_PROVIDERS" />
            </SettingRow>
            <SettingRow label="Issuer URL" :hint="t('settings.sso.issuerHint')" wide>
              <input v-model.trim="form.issuer" class="k-input is-mono" :placeholder="provider.issuer" />
              <small v-if="errors.issuer" class="spage__err">{{ errors.issuer }}</small>
            </SettingRow>
            <SettingRow label="Client ID" wide>
              <input v-model.trim="form.clientId" class="k-input is-mono" placeholder="kazami-hub" />
              <small v-if="errors.clientId" class="spage__err">{{ errors.clientId }}</small>
            </SettingRow>
            <SettingRow label="Client secret" :hint="t('settings.sso.secretHint')" wide>
              <div v-if="!replacing && secret" class="spage__inline">
                <code>••••••••{{ secret.last4 }}</code>
                <small class="spage__muted">{{ t('settings.setAgo', { ago: monthsAgo(secret.setAt) }) }}</small>
                <UiButton variant="quiet" size="sm" @click="replacing = true">{{ t('settings.replace') }}</UiButton>
              </div>
              <div v-else class="spage__inline sso__secret">
                <SecretInput v-model="draft" :placeholder="t('settings.sso.secretPlaceholder')" @enter="saveSecret" />
                <UiButton variant="primary" size="sm" :disabled="busy || !draft.trim()" @click="saveSecret">{{ t('common.save') }}</UiButton>
                <UiButton v-if="secret" variant="quiet" size="sm" @click="(replacing = false), (draft = '')">{{ t('common.cancel') }}</UiButton>
              </div>
              <small v-if="secretError" class="spage__err">{{ secretError }}</small>
            </SettingRow>
            <SettingRow label="Redirect URI" :hint="t('settings.sso.redirectHint')" wide>
              <span class="spage__inline"><code>{{ hub.redirectUrl }}</code><UiCopyButton :text="hub.redirectUrl" compact /></span>
            </SettingRow>
            <SettingRow label="Scopes" wide>
              <UiTagsInput v-model="form.scopes" :placeholder="t('settings.sso.scopesPlaceholder')" />
              <small v-if="errors.scopes" class="spage__err">{{ errors.scopes }}</small>
            </SettingRow>
          </template>

          <template v-else>
            <SettingRow :label="t('settings.sso.metadata')" :hint="t('settings.sso.metadataHint')" wide>
              <input v-model.trim="form.metadataUrl" class="k-input is-mono" placeholder="https://idp.company.com/saml/metadata" />
              <small v-if="errors.metadataUrl" class="spage__err">{{ errors.metadataUrl }}</small>
            </SettingRow>
            <SettingRow label="Entity ID (SP)" wide>
              <span class="spage__inline"><code>{{ hub.entityId }}</code><UiCopyButton :text="hub.entityId" compact /></span>
            </SettingRow>
            <SettingRow label="ACS URL" :hint="t('settings.sso.acsHint')" wide>
              <span class="spage__inline"><code>{{ hub.acsUrl }}</code><UiCopyButton :text="hub.acsUrl" compact /></span>
            </SettingRow>
            <SettingRow :label="t('settings.sso.fingerprint')" :hint="t('settings.sso.fingerprintHint')" wide>
              <input v-model.trim="form.fingerprint" class="k-input is-mono" placeholder="AB:CD:…" />
              <small v-if="errors.fingerprint" class="spage__err">{{ errors.fingerprint }}</small>
            </SettingRow>
          </template>

          <SettingRow :label="t('settings.sso.claims')" :hint="t('settings.sso.claimsHint')" wide>
            <div class="sso__claims">
              <label><span>{{ t('settings.sso.claimEmail') }}</span><input v-model.trim="form.claimEmail" class="k-input is-mono" /></label>
              <label><span>{{ t('settings.sso.claimName') }}</span><input v-model.trim="form.claimName" class="k-input is-mono" /></label>
              <label><span>{{ t('settings.sso.claimGroups') }}</span><input v-model.trim="form.claimGroups" class="k-input is-mono" :placeholder="provider.groups || t('settings.sso.noGroups')" /></label>
            </div>
            <small v-if="errors.claimEmail || errors.claimName || errors.claimGroups" class="spage__err">{{ errors.claimEmail || errors.claimName || errors.claimGroups }}</small>
          </SettingRow>
        </fieldset>
      </template>
    </SettingsSection>

    <template v-if="form.enabled">
      <SettingsSection :title="t('settings.sso.usersTitle')">
        <fieldset class="plain" :disabled="!canEdit">
          <SettingRow :label="t('settings.sso.jit')" :hint="t('settings.sso.jitHint')">
            <UiSwitch v-model="form.jit" />
          </SettingRow>
          <SettingRow v-if="form.jit" :label="t('settings.sso.defaultRole')" :hint="t('settings.sso.defaultRoleHint')">
            <UiSelect v-model="form.defaultRole" :options="roleOptions" />
            <small v-if="errors.defaultRole" class="spage__err">{{ errors.defaultRole }}</small>
          </SettingRow>
          <SettingRow :label="t('settings.sso.domains')" :hint="t('settings.sso.domainsHint')" wide>
            <UiTagsInput v-model="form.domains" :placeholder="t('settings.sso.domainsPlaceholder')" />
            <small v-if="errors.domains" class="spage__err">{{ errors.domains }}</small>
          </SettingRow>
          <SettingRow :label="t('settings.sso.enforce')" :hint="t('settings.sso.enforceHint')">
            <UiSwitch v-model="form.enforce" />
            <small v-if="errors.enforce" class="spage__err">{{ errors.enforce }}</small>
          </SettingRow>
        </fieldset>
        <p v-if="enforceRisk" class="sso__warn">
          <CircleAlert :size="15" />{{ t('settings.sso.enforceRisk') }}
        </p>
      </SettingsSection>

      <SettingsSection
        :title="t('settings.sso.mappingsTitle')"
        :description="t('settings.sso.mappingsDescription')"
      >
        <template v-if="canEdit" #actions>
          <UiButton variant="ghost" size="sm" @click="sso.addMapping()"><Plus />{{ t('settings.sso.addGroup') }}</UiButton>
        </template>
        <p v-if="errors.mappings" class="spage__err" role="alert">{{ errors.mappings }}</p>
        <fieldset v-if="form.mappings.length" class="plain" :disabled="!canEdit">
          <ul class="spage__list">
            <li v-for="m in form.mappings" :key="m.id" class="map">
              <input v-model.trim="m.group" class="k-input is-mono" :placeholder="t('settings.sso.groupPlaceholder')" />
              <span class="map__arrow">→</span>
              <UiSelect v-model="m.role" :options="roleOptions" />
              <UiButton variant="quiet" size="sm" icon-only :title="t('common.remove')" @click="sso.removeMapping(m)"><Trash2 /></UiButton>
            </li>
          </ul>
        </fieldset>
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

.sso__status.is-ok > svg {
  color: var(--status-ok);
}

.sso__status.is-err {
  color: var(--crit-text);
}

.sso__status.is-wait > svg {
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
  color: var(--crit-text);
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
