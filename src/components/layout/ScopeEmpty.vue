<script setup>
import UiButton from '@/components/ui/UiButton.vue'
import { useProjectScope } from '@/composables/useProjectScope'
import { t } from '@/i18n'

// The selected project has nothing while others do: otherwise an empty list looks like lost data
const { project, pick } = useProjectScope()
</script>

<template>
  <div class="scope-empty">
    <p>{{ t('layout.scope.empty', { name: project?.name }) }}</p>
    <UiButton variant="ghost" @click="pick(null)">{{ t('layout.scope.showAll') }}</UiButton>
  </div>
</template>

<style scoped>
.scope-empty {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 14px;
  padding: 48px 0;
  font-size: 14px;
  color: var(--color-slate-gray);
}
</style>
