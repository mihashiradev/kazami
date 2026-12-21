<script setup>
import { computed, ref, watch } from 'vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SmtpFields from '@/components/settings/SmtpFields.vue'
import SetupTest from '@/components/setup/SetupTest.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAuth } from '@/composables/useAuth'
import { useSettings } from '@/composables/useSettings'
import { t } from '@/i18n'

// Mail server: only in the demo for now, it will appear on the hub together with notifications
const st = useSettings()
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
const mailTo = computed(() => auth.user.value?.email ?? st.state.org.supportEmail)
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
</script>

<template>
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
</template>

<style scoped src="../../../views/settings/page.css"></style>
<style scoped>
.mail {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
</style>
