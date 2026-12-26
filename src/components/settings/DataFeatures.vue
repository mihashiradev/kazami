<script setup>
import { computed, ref } from 'vue'
import { Trash2 } from 'lucide-vue-next'
import { useModules } from '@backend/hub'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction, useLoad } from '@/composables/useAction'
import { bytesText } from '@/lib/format'
import { t } from '@/i18n'

// Features of the whole hub that not everyone needs: traces, uptime checks and clusters. Only for hub owners
const mod = useModules()
const { ready, failed } = useLoad(mod.load)
const { busy, error, run } = useAction()

const asking = ref('') // drop | checks: waiting for confirmation
async function drop() {
  await run(mod.dropTraces)
  asking.value = ''
}

// If someone needs the checks, we first say what will stop
const lost = computed(() => {
  const { working, pages } = mod.used.value
  return [working && t('settings.data.checksWorking', { n: working }), pages && t('settings.data.checksPages', { n: pages })].filter(Boolean).join(', ')
})
async function setChecks(on) {
  if (!on && asking.value !== 'checks') {
    await run(mod.load) // checks may have been created while the page was open
    if (lost.value) return (asking.value = 'checks')
  }
  await run(() => mod.set({ checks: on }))
  asking.value = ''
}
</script>

<template>
  <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
  <SettingsSection v-else-if="ready && mod.hubOwner.value" :title="t('settings.data.featuresTitle')" :description="t('settings.data.featuresDescription')">
    <p v-if="error" class="spage__err" role="alert">{{ error }}</p>
    <div>
      <SettingRow :label="t('settings.data.moduleTraces')" :hint="t(mod.traces.value ? 'settings.data.moduleTracesOn' : 'settings.data.moduleTracesOff')">
        <UiSwitch :model-value="mod.traces.value" :disabled="busy" :aria-label="t('settings.data.moduleTraces')" @update:model-value="run(() => mod.set({ traces: $event }))" />
      </SettingRow>
      <SettingRow
        v-if="mod.bytes.value"
        :label="t('settings.data.moduleStored')"
        :hint="t(mod.traces.value ? 'settings.data.moduleStoredOn' : 'settings.data.moduleStoredOff', { size: bytesText(mod.bytes.value) })"
      >
        <UiButton v-if="asking !== 'drop'" variant="ghost" size="sm" @click="asking = 'drop'"><Trash2 />{{ t('settings.data.moduleDrop') }}</UiButton>
        <template v-else>
          <UiButton variant="quiet" size="sm" @click="asking = ''">{{ t('common.cancel') }}</UiButton>
          <UiButton variant="primary" size="sm" class="drop" :disabled="busy" @click="drop">{{ t('settings.data.moduleDropConfirm') }}</UiButton>
        </template>
      </SettingRow>
      <SettingRow :label="t('settings.data.moduleChecks')" :hint="t(mod.checks.value ? 'settings.data.moduleChecksOn' : 'settings.data.moduleChecksOff')">
        <UiSwitch :model-value="mod.checks.value" :disabled="busy || asking === 'checks'" :aria-label="t('settings.data.moduleChecks')" @update:model-value="setChecks" />
      </SettingRow>
      <SettingRow :label="t('nav.clusters')" :hint="t(mod.clusters.value ? 'settings.data.moduleClustersOn' : 'settings.data.moduleClustersOff')">
        <UiSwitch :model-value="mod.clusters.value" :disabled="busy" :aria-label="t('nav.clusters')" @update:model-value="run(() => mod.set({ clusters: $event }))" />
      </SettingRow>
    </div>
    <div v-if="asking === 'checks'" class="ask" role="alert">
      <p>{{ t('settings.data.checksAsk', { what: lost }) }}</p>
      <UiButton variant="primary" size="sm" :disabled="busy" @click="setChecks(false)">{{ t('settings.data.checksOffConfirm') }}</UiButton>
      <UiButton variant="ghost" size="sm" @click="asking = ''">{{ t('common.cancel') }}</UiButton>
    </div>
  </SettingsSection>
</template>

<style scoped src="../../views/settings/page.css"></style>
<style scoped>
.drop.drop {
  background: var(--status-crit);
}

.ask {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.ask p {
  flex: 1 1 100%;
  font-size: 13px;
  line-height: 1.5;
}
</style>
