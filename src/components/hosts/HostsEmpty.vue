<script setup>
import { Plus, Server } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import { t } from '@/i18n'

// No hosts yet: what this is and how to add the first one
defineProps({ canAdd: { type: Boolean, default: true }, title: { type: String, default: '' } })
defineEmits(['add'])
</script>

<template>
  <UiEmpty :icon="Server" :title="title || t('hosts.simple.emptyTitle')" :text="t('hosts.simple.emptyText')">
    <UiButton v-if="canAdd" variant="primary" @click="$emit('add')"><Plus />{{ t('hosts.list.add') }}</UiButton>
  </UiEmpty>
</template>
