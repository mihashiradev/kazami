<script setup>
import { computed } from 'vue'
import { TriangleAlert } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import UiTagsInput from '@/components/ui/UiTagsInput.vue'
import { tr, useSettings } from '@/composables/useSettings'
import { t } from '@/i18n'
import { stamp } from '@/lib/time'

// Security: password sign-in, second factor, sessions, access by IP and the audit log
const st = useSettings()
const sec = st.state.security

const mfaOptions = [
  { value: 'off', label: t('settings.security.mfaOff') },
  { value: 'admins', label: t('settings.security.mfaAdmins') },
  { value: 'all', label: t('settings.security.mfaAll') },
]
const sessionOptions = [8, 12, 24, 72, 168].map((h) => ({ value: h, label: h < 24 ? t('format.h', { n: h }) : h === 24 ? t('settings.security.day') : t('settings.daysShort', { n: h / 24 }) }))
const idleOptions = [15, 30, 60, 240, 0].map((m) => ({ value: m, label: m === 0 ? t('settings.security.stayIn') : m < 60 ? t('format.min', { n: m }) : t('format.h', { n: m / 60 }) }))
const auditOptions = [90, 180, 365, 730].map((d) => ({ value: d, label: d < 365 ? t('settings.daysShort', { n: d }) : d === 365 ? t('settings.security.year') : t('settings.security.twoYears') }))

// Without a password the only way in is SSO: without working SSO this would lock everyone out
const lockout = computed(() => !sec.passwordLogin && !(st.state.sso.enabled && st.state.sso.lastTest?.ok))
const badIps = computed(() => sec.ipAllowlist.filter((ip) => !/^(\d{1,3}\.){3}\d{1,3}(\/\d{1,2})?$|^[0-9a-f:]+(\/\d{1,3})?$/i.test(ip)))
const withoutMfa = computed(() => {
  const need = (u) => sec.mfa === 'all' || (sec.mfa === 'admins' && ['owner', 'admin'].includes(u.role))
  return st.state.users.filter((u) => u.status === 'active' && u.auth === 'password' && !u.mfa && need(u)).length
})
</script>

<template>
  <div class="spage">
    <SettingsSection :title="t('settings.security.loginTitle')">
      <div>
        <SettingRow :label="t('settings.security.passwordLogin')" :hint="t('settings.security.passwordLoginHint')">
          <UiSwitch v-model="sec.passwordLogin" />
        </SettingRow>
        <SettingRow v-if="sec.passwordLogin" :label="t('settings.security.passwordMin')">
          <input v-model.number="sec.passwordMin" class="k-input spage__num tnum" type="number" min="8" max="64" />
        </SettingRow>
        <SettingRow :label="t('settings.security.mfa')" :hint="t('settings.security.mfaHint')">
          <UiSegmented v-model="sec.mfa" :options="mfaOptions" size="sm" :label="t('settings.security.mfa')" />
        </SettingRow>
      </div>
      <p v-if="lockout" class="sec__warn"><TriangleAlert :size="15" />{{ t('settings.security.lockout') }}</p>
      <p v-if="withoutMfa" class="sec__note">
        {{ t('settings.security.withoutMfa', withoutMfa) }}
      </p>
    </SettingsSection>

    <SettingsSection :title="t('settings.security.sessionsTitle')">
      <div>
        <SettingRow :label="t('settings.security.sessionLength')" :hint="t('settings.security.sessionLengthHint')">
          <UiSelect v-model="sec.sessionHours" :options="sessionOptions" />
        </SettingRow>
        <SettingRow :label="t('settings.security.idle')" :hint="t('settings.security.idleHint', { role: st.roleName('viewer') })">
          <UiSelect v-model="sec.idleMinutes" :options="idleOptions" />
        </SettingRow>
      </div>
    </SettingsSection>

    <SettingsSection :title="t('settings.security.ipTitle')" :description="t('settings.security.ipDescription')">
      <UiTagsInput v-model="sec.ipAllowlist" :placeholder="t('settings.security.ipPlaceholder')" />
      <p v-if="badIps.length" class="spage__err">{{ t('settings.security.badIps', { list: badIps.join(', ') }) }}</p>
    </SettingsSection>

    <SettingsSection :title="t('settings.security.auditTitle')" :description="t('settings.security.auditDescription')">
      <div>
        <SettingRow :label="t('settings.security.auditKeep')">
          <UiSelect v-model="sec.auditDays" :options="auditOptions" />
        </SettingRow>
      </div>
      <ul v-if="st.state.audit.length" class="spage__list">
        <li v-for="a in st.state.audit.slice(0, 8)" :key="a.id" class="aud">
          <time class="tnum">{{ stamp(a.at) }}</time>
          <span><b>{{ a.by }}</b> {{ tr(a.action, a.params) }}<template v-if="a.target"> · <code>{{ a.target }}</code></template></span>
        </li>
      </ul>
      <p v-else class="spage__muted">{{ t('settings.security.auditEmpty') }}</p>
    </SettingsSection>
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.sec__warn {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: #a63a29;
}

.sec__note {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.aud {
  display: grid;
  grid-template-columns: 130px minmax(0, 1fr);
  gap: 12px;
  padding: 10px 16px;
  font-size: 13px;
}

.aud time {
  color: var(--color-slate-gray);
}

.aud b {
  font-weight: 500;
}

@container (max-width: 520px) {
  .aud {
    grid-template-columns: minmax(0, 1fr);
    gap: 2px;
  }
}
</style>
