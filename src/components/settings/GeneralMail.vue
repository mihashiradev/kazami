<script setup>
import { computed, ref, watch } from 'vue'
import { useMail } from '@backend/mail'
import DraftBar from '@/components/settings/DraftBar.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SmtpFields from '@/components/settings/SmtpFields.vue'
import SetupTest from '@/components/setup/SetupTest.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction, useLoad } from '@/composables/useAction'
import { t } from '@/i18n'

// The organization's mail server. Edits are saved with a button: a half-typed address must not stop the emails
const mail = useMail()
const { form, info, dirty } = mail
const { ready, failed } = useLoad(mail.load)
const save = useAction()
const test = useAction()

const result = computed(() => {
  if (test.busy.value) return { state: 'running' }
  if (test.error.value) return { state: 'fail', error: test.error.value }
  if (!info.lastTest) return null
  return info.lastTest.ok ? { state: 'ok' } : { state: 'fail', error: info.lastTest.error }
})
const round = ref(0) // after cancel the password field shows again that a password is set
function cancel() {
  mail.cancel()
  round.value++
}
// Synchronously: the "settings were changed by someone else" rejection comes after the form has updated
watch(form, save.clear, { flush: 'sync' })
</script>

<template>
  <SettingsSection :title="t('smtp.title')" :description="t('smtp.description')">
    <template #actions>
      <UiSwitch v-if="ready" v-model="form.enabled" :disabled="!mail.canEdit.value">{{ t('smtp.enabled') }}</UiSwitch>
    </template>
    <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
    <UiAutoHeight v-else-if="ready">
      <div class="mail">
        <fieldset v-if="form.enabled" class="mail__form" :disabled="!mail.canEdit.value">
          <SmtpFields :key="`${info.version}/${round}`" :config="form" v-model:password="form.password" :errors="save.fields.value" :password-last4="info.last4" />
        </fieldset>
        <p v-else class="spage__muted">{{ t('smtp.off') }}</p>
        <DraftBar :shown="dirty" :busy="save.busy.value" :error="save.error.value" @save="save.run(mail.save)" @cancel="cancel" />
        <SetupTest
          v-if="form.enabled && !dirty && mail.canEdit.value"
          :result="result"
          :label="t('smtp.test')"
          :running="t('smtp.testing')"
          :ok="t('smtp.testOk', { email: info.lastTest?.to ?? mail.to.value })"
          :hint="t('smtp.testTo', { email: mail.to.value })"
          @test="test.run(mail.test)"
        />
      </div>
    </UiAutoHeight>
  </SettingsSection>
</template>

<style scoped src="../../views/settings/page.css"></style>
<style scoped>
.mail,
.mail__form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.mail__form {
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
}
</style>
