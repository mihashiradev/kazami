<script setup>
import { Plus } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import { t } from '@/i18n'

// No hosts yet: what this is and how to add the first one
defineProps({ canAdd: { type: Boolean, default: true } })
defineEmits(['add'])
</script>

<template>
  <div class="hosts-empty">
    <h2>{{ t('hosts.simple.emptyTitle') }}</h2>
    <p>{{ t('hosts.simple.emptyText') }}</p>
    <UiButton v-if="canAdd" variant="primary" @click="$emit('add')"><Plus />{{ t('hosts.list.add') }}</UiButton>
  </div>
</template>

<style scoped>
.hosts-empty {
  display: flex;
  flex-direction: column;
  gap: 10px;
  align-items: flex-start;
  max-width: 560px;
  padding: 28px 0;
}

.hosts-empty h2 {
  font-size: 16px;
  font-weight: 500;
}

.hosts-empty p {
  margin-bottom: 6px;
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}
</style>
