<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AuthPage from '@/components/account/AuthPage.vue'
import LinkFailed from '@/components/account/LinkFailed.vue'
import SetupField from '@/components/setup/SetupField.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { getReset, resetPassword } from '@/api/hub/links'
import { useAuth } from '@/composables/useAuth'
import { t } from '@/i18n'

// New password by the link from an email
const auth = useAuth()
const router = useRouter()
const token = useRoute().params.token

const info = ref(null)
const failed = ref(null)
getReset(token).then(
  (v) => (info.value = v),
  (e) => (failed.value = e),
)

const password = ref('')
const repeat = ref('')
const errors = ref({})
const error = ref('')
const busy = ref(false)
const done = ref(false)

function check() {
  const min = info.value.passwordMin
  if (password.value.length < min) return { password: t('setup.owner.passwordErr', { n: min }) }
  if (password.value !== repeat.value) return { repeat: t('setup.owner.password2Err') }
  return {}
}

async function save() {
  if (busy.value) return
  error.value = ''
  errors.value = check()
  if (Object.keys(errors.value).length) return
  busy.value = true
  try {
    await resetPassword(token, password.value)
    done.value = true
    await auth.reload() // the hub has ended all sessions of this person, possibly this one too
  } catch (e) {
    errors.value = e.fields ?? {}
    if (!errors.value.password) error.value = e.text ?? String(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <LinkFailed v-if="failed" :error="failed" :hint="t('hub.link.badReset')" />

  <AuthPage v-else-if="done" :title="t('hub.reset.doneTitle')" :text="t('hub.reset.doneText')">
    <UiButton variant="primary" class="apage__go" @click="router.replace('/login')">{{ t('hub.link.toSignIn') }}</UiButton>
  </AuthPage>

  <AuthPage v-else-if="info" :title="t('hub.reset.title')" :text="t('hub.reset.text', { email: info.email })" :error="error">
    <input type="email" :value="info.email" autocomplete="username" hidden readonly />
    <SetupField :label="t('hub.reset.password')" :error="errors.password" :hint="t('setup.owner.passwordHint', { n: info.passwordMin })">
      <SecretInput v-model="password" :mono="false" autocomplete="new-password" :invalid="!!errors.password" @enter="save" />
    </SetupField>
    <SetupField :label="t('setup.owner.password2')" :error="errors.repeat">
      <SecretInput v-model="repeat" :mono="false" autocomplete="new-password" :invalid="!!errors.repeat" @enter="save" />
    </SetupField>
    <UiButton variant="primary" class="apage__go" :disabled="busy" @click="save">{{ t('hub.reset.save') }}</UiButton>
  </AuthPage>
</template>
