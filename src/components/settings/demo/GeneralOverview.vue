<script setup>
import { ArrowRight, Check } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import { MODES, useOverview } from '@/composables/useOverview'
import { t } from '@/i18n'

// The Overview view: a personal setting, kept in the browser. It will appear on the hub together with the Overview itself
const ov = useOverview()
</script>

<template>
  <SettingsSection :title="t('settings.general.overviewTitle')" :description="t('settings.general.overviewDescription')">
    <div class="modes" role="radiogroup" :aria-label="t('settings.general.overviewAria')">
      <button
        v-for="m in MODES"
        :key="m.value"
        type="button"
        role="radio"
        class="mode"
        :class="{ 'is-on': ov.state.mode === m.value }"
        :aria-checked="ov.state.mode === m.value"
        @click="ov.state.mode = m.value"
      >
        <span class="mode__check"><Check v-if="ov.state.mode === m.value" :size="12" :stroke-width="2.6" /></span>
        <b>{{ m.label }}</b>
        <small>{{ m.hint }}</small>
      </button>
    </div>
    <div class="spage__inline">
      <RouterLink to="/" class="more__link">{{ t('settings.general.openOverview') }} <ArrowRight :size="14" /></RouterLink>
      <RouterLink v-if="ov.state.mode === 'custom'" :to="{ path: '/', query: { edit: '1' } }" class="more__link">{{ t('settings.general.editWidgets') }} <ArrowRight :size="14" /></RouterLink>
    </div>
  </SettingsSection>
</template>

<style scoped src="../../../views/settings/page.css"></style>
<style scoped src="../general.css"></style>
