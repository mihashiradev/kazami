<script setup>
import { computed } from 'vue'
import { useRetention } from '@backend/settings'
import DataBackups from '@/components/settings/DataBackups.vue'
import DataDownsample from '@/components/settings/DataDownsample.vue'
import DataFeatures from '@/components/settings/DataFeatures.vue'
import RetentionPicker from '@/components/settings/RetentionPicker.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import { useLoad } from '@/composables/useAction'
import { vColumns } from '@/lib/columns'
import { t } from '@/i18n'

// Data: how long to keep metrics, logs and traces, downsampling of old metrics, hub features and backups
const store = useRetention()
const { ready, failed } = useLoad(store.load)

const ALL = [
  { key: 'metrics', label: t('settings.data.metrics'), options: [7, 14, 30, 90, 180, 365] },
  { key: 'logs', label: t('settings.data.logs'), options: [3, 7, 14, 30, 90] },
  { key: 'traces', label: t('settings.data.traces'), options: [1, 3, 7, 14] },
]
const signals = computed(() => ALL.filter((s) => store.signals.value.includes(s.key)))
</script>

<template>
  <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
  <div v-else-if="ready" v-columns="1240" class="spage">
    <SettingsSection :title="t('settings.data.retentionTitle')" :description="t('settings.data.retentionDescription')">
      <div>
        <SettingRow v-for="s in signals" :key="s.key" :label="s.label" :hint="store.hints.value[s.key]">
          <RetentionPicker
            :value="store.days[s.key]"
            :options="s.options"
            :disabled="!store.canEdit.value"
            :label="t('settings.data.retentionAria', { signal: s.label })"
            :save="(days, confirm) => store.save(s.key, days, confirm)"
          />
        </SettingRow>
        <DataDownsample :store="store" />
      </div>
      <p class="data__total tnum">{{ store.summary.value }}</p>
    </SettingsSection>

    <DataFeatures />

    <DataBackups />
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.data__total {
  font-size: 13px;
  color: var(--color-slate-gray);
}
</style>
