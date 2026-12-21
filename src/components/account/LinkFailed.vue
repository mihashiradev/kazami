<script setup>
import { computed } from 'vue'
import AuthPage from './AuthPage.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { t } from '@/i18n'

// A link from an email did not open: it has expired or the hub did not respond
const props = defineProps({
  error: { type: Object, required: true }, // ApiError
  hint: { type: String, required: true }, // what to do if the link has expired
})
const expired = computed(() => props.error.code === 'link_expired')
const reload = () => location.reload()
</script>

<template>
  <AuthPage v-if="expired" :title="t('hub.link.badTitle')" :text="`${error.text}. ${hint}`">
    <UiButton variant="ghost" class="apage__go" @click="$router.push('/login')">{{ t('hub.link.toSignIn') }}</UiButton>
  </AuthPage>
  <AuthPage v-else :title="t('hub.link.failed')" :text="error.text">
    <UiButton variant="primary" class="apage__go" @click="reload">{{ t('hub.down.retry') }}</UiButton>
  </AuthPage>
</template>
