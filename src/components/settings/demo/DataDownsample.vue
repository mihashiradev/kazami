<script setup>
import SettingRow from '@/components/settings/SettingRow.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useSettings } from '@/composables/useSettings'
import { t } from '@/i18n'

// Downsampling of old metrics. Not connected on the hub yet
const { data } = useSettings().state

const afterOptions = [3, 7, 14, 30].map((d) => ({ value: d, label: t('settings.data.after', { n: d }) }))
const stepOptions = [
  { value: '5m', label: t('settings.data.step5m') },
  { value: '1h', label: t('settings.data.step1h') },
]
</script>

<template>
  <SettingRow :label="t('settings.data.downsample')" :hint="t('settings.data.downsampleHint')">
    <UiSwitch v-model="data.downsample.enabled" />
  </SettingRow>
  <SettingRow v-if="data.downsample.enabled" :label="t('settings.data.when')" :hint="t('settings.data.whenHint')">
    <UiSelect v-model="data.downsample.afterDays" :options="afterOptions" size="sm" />
    <UiSelect v-model="data.downsample.step" :options="stepOptions" size="sm" />
  </SettingRow>
</template>
