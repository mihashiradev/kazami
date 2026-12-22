<script setup>
import UiButton from '@/components/ui/UiButton.vue'
import { t } from '@/i18n'

// Unsaved form edits: "Save" and "Cancel"
defineProps({
  shown: Boolean,
  busy: Boolean,
  error: { type: String, default: '' },
  label: { type: String, default: '' },
})
defineEmits(['save', 'cancel'])
</script>

<template>
  <Transition name="draft">
    <div v-if="shown" class="draft">
      <p v-if="error" class="is-err" role="alert">{{ error }}</p>
      <p v-else>{{ t('settings.unsaved') }}</p>
      <UiButton variant="quiet" size="sm" :disabled="busy" @click="$emit('cancel')">{{ t('common.cancel') }}</UiButton>
      <UiButton variant="primary" size="sm" :disabled="busy" @click="$emit('save')">{{ label || t('common.save') }}</UiButton>
    </div>
  </Transition>
</template>

<style scoped>
.draft {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 10px 10px 10px 16px;
  border-radius: 14px;
  font-size: 13px;
  background: var(--color-paper-white);
}

.draft p {
  flex: 1 1 180px;
  color: var(--color-slate-gray);
}

.draft .is-err {
  color: var(--crit-text);
}

.draft-enter-active,
.draft-leave-active {
  transition: opacity 0.2s;
}

.draft-enter-from,
.draft-leave-to {
  opacity: 0;
}
</style>
