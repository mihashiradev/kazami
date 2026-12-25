<script setup>
import { SearchX } from 'lucide-vue-next'
import UiButton from './UiButton.vue'
import UiEmpty from './UiEmpty.vue'
import { t } from '@/i18n'

// There is data, but nothing matches the search or filter
defineProps({ text: { type: String, required: true }, reset: { type: Boolean, default: true } })
defineEmits(['reset'])
</script>

<template>
  <UiEmpty :icon="SearchX" :title="t('common.nothingFound')" :text="text">
    <UiButton v-if="reset" variant="ghost" @click="$emit('reset')">{{ t('hosts.list.resetFilters') }}</UiButton>
  </UiEmpty>
</template>
