<script setup>
import AuthPage from '@/components/account/AuthPage.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { t } from '@/i18n'

// The hub did not respond when the page was opened
defineProps({ error: { type: String, default: '' } })
const retry = () => location.reload()
</script>

<template>
  <AuthPage :title="t('hub.down.title')" :text="t('hub.down.text')" :error="error">
    <UiButton variant="primary" class="apage__go" @click="retry">{{ t('hub.down.retry') }}</UiButton>
  </AuthPage>
</template>
