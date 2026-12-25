<script setup>
import { FolderOpen } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import { useProjectScope } from '@/composables/useProjectScope'
import { t } from '@/i18n'

// The selected project has nothing while others do: otherwise an empty list looks like lost data
const { project, pick } = useProjectScope()
</script>

<template>
  <UiEmpty :icon="FolderOpen" :title="t('layout.scope.empty', { name: project?.name })">
    <UiButton variant="ghost" @click="pick(null)">{{ t('layout.scope.showAll') }}</UiButton>
  </UiEmpty>
</template>
