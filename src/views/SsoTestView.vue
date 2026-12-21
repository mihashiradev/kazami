<script setup>
import AuthPage from '@/components/account/AuthPage.vue'
import { announceSsoTest } from '@backend/sso'
import { t } from '@/i18n'

// The provider returns here after a test sign-in from settings. The result is shown by the screen
// it was started from, and this window closes; if the browser does not allow it, ask to close it.
announceSsoTest()
window.close()
</script>

<template>
  <AuthPage :title="t('auth.sso.testDone')" :text="t('auth.sso.testClose')" />
</template>
