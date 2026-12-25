<script setup>
import { Check } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import { t } from '@/i18n'

// What is in the menu: services or containers. The other list stays on the neighbouring tab
defineProps({ disabled: { type: Boolean, default: false } })
const value = defineModel({ type: String, required: true })
const OPTIONS = ['services', 'containers']
</script>

<template>
  <SettingsSection :title="t('settings.general.workloadsTitle')" :description="t('settings.general.workloadsDescription')">
    <div class="modes" role="radiogroup" :aria-label="t('settings.general.workloadsTitle')">
      <button
        v-for="o in OPTIONS"
        :key="o"
        type="button"
        role="radio"
        class="mode"
        :class="{ 'is-on': value === o }"
        :aria-checked="value === o"
        :disabled="disabled"
        @click="value = o"
      >
        <span class="mode__check"><Check v-if="value === o" :size="12" :stroke-width="2.6" /></span>
        <b>{{ t(`nav.${o}`) }}</b>
        <small>{{ t(`settings.general.workloads_${o}`) }}</small>
      </button>
    </div>
  </SettingsSection>
</template>

<style scoped src="./general.css"></style>
