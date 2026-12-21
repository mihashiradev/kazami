<script setup>
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import { t } from '@/i18n'

// Recovery codes: shown once, the hub stores only hashes
defineProps({ codes: { type: Array, required: true } })
defineEmits(['done'])
</script>

<template>
  <div class="rcodes">
    <ol class="rcodes__list tnum">
      <li v-for="c in codes" :key="c"><code>{{ c }}</code></li>
    </ol>
    <div class="rcodes__actions">
      <UiCopyButton :text="codes.join('\n')" :label="t('account.mfa.copyCodes')" />
      <UiButton variant="primary" size="sm" @click="$emit('done')">{{ t('account.mfa.savedCodes') }}</UiButton>
    </div>
  </div>
</template>

<style scoped>
.rcodes {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.rcodes__list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(120px, 1fr));
  gap: 6px;
  padding: 0;
  list-style: none;
}

.rcodes__list code {
  display: block;
  padding: 6px 10px;
  border-radius: 8px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 13px;
  background: var(--surface-card-mist);
}

.rcodes__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
</style>
