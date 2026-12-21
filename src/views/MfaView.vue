<script setup>
import { useRouter } from 'vue-router'
import AuthPage from '@/components/account/AuthPage.vue'
import MfaSetup from '@/components/account/MfaSetup.vue'
import { useAuth } from '@/composables/useAuth'
import { t } from '@/i18n'

// The organization requires a second factor: until it is set up, the rest is closed
const auth = useAuth()
const router = useRouter()

async function done() {
  await auth.reload()
  router.replace(auth.profile.value.prefs.startPage || '/')
}
</script>

<template>
  <AuthPage wide :title="t('hub.mfa.title')" :text="t('hub.mfa.text')">
    <MfaSetup :cancel-label="t('account.menu.signOut')" @cancel="router.push('/logout')" @done="done" />
  </AuthPage>
</template>
