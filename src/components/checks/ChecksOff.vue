<script setup>
import { HeartPulse } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import { t } from '@/i18n'

// Checks are turned off on the whole hub: you only get here by an old link
</script>

<template>
  <UiEmpty :icon="HeartPulse" :title="t('checks.off.title')" :text="t('checks.off.text')">
    <UiButton as="RouterLink" to="/settings/data" variant="ghost">{{ t('checks.off.settings') }}</UiButton>
  </UiEmpty>
</template>
