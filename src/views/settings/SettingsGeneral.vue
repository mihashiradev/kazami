<script setup>
import { computed, ref, watch } from 'vue'
import { ArrowRight, Check, CheckCircle2, RefreshCw } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useSettings } from '@/composables/useSettings'
import { useOrganizations } from '@/composables/useOrganizations'
import { MODES, useOverview } from '@/composables/useOverview'
import { LOCALES, locale, setLocale, t } from '@/i18n'
import { HUB } from '@/data/mock'
import { tzOptions as tzOptions_ } from '@/lib/timezones'
import { ENV, INSTANCE } from '@/data/instance'
import SmtpFields from '@/components/settings/SmtpFields.vue'
import SetupTest from '@/components/setup/SetupTest.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAuth } from '@/composables/useAuth'

// General: organization, time and interface language, hub information
const st = useSettings()
const orgs = useOrganizations()
const org = st.state.org

// The organization name is visible in the switcher at the top left, keep them in sync
const name = ref(org.name)
watch(name, (v) => {
  const clean = v.trim()
  if (!clean) return
  org.name = clean
  if (orgs.current.value) orgs.current.value.name = clean
})

const tzOptions = tzOptions_()
const weekOptions = [
  { value: 1, label: t('settings.general.monday') },
  { value: 0, label: t('settings.general.sunday') },
]
const timeOptions = [
  { value: '24', label: '14:30' },
  { value: '12', label: '2:30 PM' },
]
// ——— Mail server ———
const mail = st.state.mail
const auth = useAuth()
const mailPassword = ref('')
let pwTimer
// The new password goes to the hub once the typing stops
watch(mailPassword, (v) => {
  clearTimeout(pwTimer)
  if (v) pwTimer = setTimeout(() => st.setMailPassword(v), 700)
})
const mailErrors = computed(() => ({
  host: /^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$/i.test(mail.host) ? '' : t('smtp.hostErr'),
  port: Number.isInteger(Number(mail.port)) && mail.port > 0 && mail.port < 65536 ? '' : t('smtp.portErr'),
  from: /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(mail.from) ? '' : t('smtp.fromErr'),
}))
const mailRunning = ref(false)
const mailTo = computed(() => auth.user.value?.email ?? org.supportEmail)
const mailResult = computed(() => {
  if (mailRunning.value) return { state: 'running' }
  const r = mail.lastTest
  if (!r?.to) return null
  return r.ok ? { state: 'ok' } : { state: 'fail', error: t(r.error) }
})
function testMail() {
  mailRunning.value = true
  setTimeout(() => {
    st.testMail(mailTo.value)
    mailRunning.value = false
  }, 1400)
}

// ——— Overview view (personal setting, stored in the browser) ———
const ov = useOverview()

// ——— Hub ———
const endpoints = [
  { label: t('settings.general.epUi'), value: HUB.url },
  { label: 'OTLP gRPC', value: HUB.otlpGrpc },
  { label: 'OTLP HTTP', value: HUB.otlpHttp },
  { label: t('settings.general.epAgent'), value: HUB.agentImage },
]
const update = ref(null) // null | checking | latest
function checkUpdates() {
  update.value = 'checking'
  setTimeout(() => (update.value = 'latest'), 1200)
}
</script>

<template>
  <div class="spage">
    <SettingsSection :title="t('settings.general.orgTitle')" :description="t('settings.general.orgDescription')">
      <div>
        <SettingRow :label="t('settings.general.name')" wide>
          <input v-model="name" class="k-input spage__field" maxlength="60" />
        </SettingRow>
        <SettingRow :label="t('settings.general.slug')" :hint="t('settings.general.slugHint')" wide>
          <span class="spage__inline"><code>{{ org.slug }}</code><UiCopyButton :text="org.slug" compact /></span>
        </SettingRow>
        <SettingRow :label="t('settings.general.publicUrl')" :hint="t('settings.general.publicUrlEnv', { env: ENV.url })" wide>
          <span class="spage__inline"><code>{{ INSTANCE.publicUrl }}</code><UiCopyButton :text="INSTANCE.publicUrl" compact /></span>
        </SettingRow>
        <SettingRow :label="t('settings.general.email')" :hint="t('settings.general.emailHint')" wide>
          <input v-model.trim="org.supportEmail" class="k-input spage__field" type="email" />
        </SettingRow>
      </div>
    </SettingsSection>

    <SettingsSection :title="t('smtp.title')" :description="t('smtp.description')">
      <template #actions>
        <UiSwitch v-model="mail.enabled">{{ t('smtp.enabled') }}</UiSwitch>
      </template>
      <UiAutoHeight>
        <div v-if="mail.enabled" class="mail">
          <SmtpFields v-model:config="st.state.mail" v-model:password="mailPassword" :errors="mailErrors" :password-last4="mail.password?.last4 ?? null" />
          <SetupTest
            :result="mailResult"
            :label="t('smtp.test')"
            :running="t('smtp.testing')"
            :ok="t('smtp.testOk', { email: mail.lastTest?.to ?? mailTo })"
            :hint="t('smtp.testTo', { email: mailTo })"
            @test="testMail"
          />
        </div>
        <p v-else class="spage__muted">{{ t('smtp.off') }}</p>
      </UiAutoHeight>
    </SettingsSection>

    <SettingsSection :title="t('lang.title')" :description="t('lang.description')">
      <div class="modes" role="radiogroup" :aria-label="t('lang.title')">
        <button
          v-for="l in LOCALES"
          :key="l.value"
          type="button"
          role="radio"
          class="mode"
          :class="{ 'is-on': locale === l.value }"
          :aria-checked="locale === l.value"
          :lang="l.value"
          :title="locale === l.value ? '' : t('lang.reload')"
          @click="setLocale(l.value)"
        >
          <span class="mode__check"><Check v-if="locale === l.value" :size="12" :stroke-width="2.6" /></span>
          <b>{{ l.label }}</b>
          <small>{{ t(`lang.${l.value}`) === l.label ? l.tag : t(`lang.${l.value}`) }}</small>
        </button>
      </div>
    </SettingsSection>

    <SettingsSection :title="t('settings.general.timeTitle')" :description="t('settings.general.timeDescription')">
      <div>
        <SettingRow :label="t('settings.general.timezone')" :hint="t('settings.general.timezoneHint')">
          <UiSelect v-model="org.timezone" :options="tzOptions" />
        </SettingRow>
        <SettingRow :label="t('settings.general.weekStart')">
          <UiSegmented v-model="org.weekStart" :options="weekOptions" size="sm" :label="t('settings.general.weekStartAria')" />
        </SettingRow>
        <SettingRow :label="t('settings.general.timeFormat')">
          <UiSegmented v-model="org.timeFormat" :options="timeOptions" size="sm" :label="t('settings.general.timeFormat')" />
        </SettingRow>
      </div>
    </SettingsSection>

    <SettingsSection :title="t('settings.general.overviewTitle')" :description="t('settings.general.overviewDescription')">
      <div class="modes" role="radiogroup" :aria-label="t('settings.general.overviewAria')">
        <button
          v-for="m in MODES"
          :key="m.value"
          type="button"
          role="radio"
          class="mode"
          :class="{ 'is-on': ov.state.mode === m.value }"
          :aria-checked="ov.state.mode === m.value"
          @click="ov.state.mode = m.value"
        >
          <span class="mode__check"><Check v-if="ov.state.mode === m.value" :size="12" :stroke-width="2.6" /></span>
          <b>{{ m.label }}</b>
          <small>{{ m.hint }}</small>
        </button>
      </div>
      <div class="spage__inline">
        <RouterLink to="/" class="more__link">{{ t('settings.general.openOverview') }} <ArrowRight :size="14" /></RouterLink>
        <RouterLink v-if="ov.state.mode === 'custom'" :to="{ path: '/', query: { edit: '1' } }" class="more__link">{{ t('settings.general.editWidgets') }} <ArrowRight :size="14" /></RouterLink>
      </div>
    </SettingsSection>

    <SettingsSection :title="t('settings.general.hubTitle')">
      <template #description>
        <span class="hub__state"><UiStatusDot status="ok" /> {{ t('settings.general.hubRunning', { version: HUB.version }) }} · {{ t('settings.general.services', HUB.services) }} · TSDB {{ t('format.gb', { n: HUB.tsdbGb }) }}</span>
      </template>
      <template #actions>
        <UiButton variant="ghost" size="sm" :disabled="update === 'checking'" @click="checkUpdates">
          <RefreshCw :class="{ 'is-spin': update === 'checking' }" />{{ t('settings.general.checkUpdates') }}
        </UiButton>
      </template>
      <p v-if="update === 'latest'" class="hub__latest"><CheckCircle2 :size="15" />{{ t('settings.general.latest', { version: HUB.version }) }}</p>
      <ul class="spage__list">
        <li v-for="e in endpoints" :key="e.label" class="hub__ep">
          <span>{{ e.label }}</span>
          <code>{{ e.value }}</code>
          <UiCopyButton :text="e.value" compact />
        </li>
      </ul>
    </SettingsSection>

    <div class="more is-full">
      <RouterLink to="/notifications" class="more__link">{{ t('settings.general.linkNotifications') }} <ArrowRight :size="14" /></RouterLink>
      <RouterLink to="/projects" class="more__link">{{ t('settings.general.linkProjects') }} <ArrowRight :size="14" /></RouterLink>
      <RouterLink to="/sources?tab=tokens" class="more__link">{{ t('settings.general.linkTokens') }} <ArrowRight :size="14" /></RouterLink>
    </div>
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.modes {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 8px;
}

.mode {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 14px 40px 14px 14px;
  border-radius: 14px;
  text-align: left;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: box-shadow 0.15s;
}

.mode:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.mode.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.mode b {
  font-size: 14px;
  font-weight: 500;
}

.mode small {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.mode__check {
  position: absolute;
  top: 14px;
  right: 14px;
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  color: var(--color-paper-white);
  box-shadow: inset 0 0 0 1.5px var(--color-smoke-gray);
}

.mode.is-on .mode__check {
  background: var(--color-ink-black);
  box-shadow: none;
}

.mail {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.hub__state {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.hub__latest {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: var(--status-ok);
}

.hub__ep {
  display: grid;
  grid-template-columns: 150px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 10px 10px 10px 16px;
  font-size: 13px;
}

.hub__ep > span {
  color: var(--color-slate-gray);
}

.hub__ep code {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.is-spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.more {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 18px;
  padding: 4px 4px 0;
}

.more__link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--color-slate-gray);
  transition: color 0.15s, gap 0.2s var(--ease-out);
}

.more__link:hover {
  gap: 9px;
  color: var(--color-ink-black);
}

@container (max-width: 560px) {
  .hub__ep {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .hub__ep > span {
    grid-column: 1 / -1;
    font-size: 12px;
  }
}
</style>
