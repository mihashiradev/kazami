<script setup>
import { ref } from 'vue'
import { Trash2 } from 'lucide-vue-next'
import { useTracesModule } from '@backend/hub'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction, useLoad } from '@/composables/useAction'
import { bytesText } from '@/lib/format'
import { t } from '@/i18n'

// Traces on the whole hub: whether to accept them and what to do with those already stored. Only for hub owners
const mod = useTracesModule()
const { ready, failed } = useLoad(mod.load)
const { busy, error, run } = useAction()

const asking = ref(false)
async function drop() {
  await run(mod.drop)
  asking.value = false
}
</script>

<template>
  <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
  <SettingsSection v-else-if="ready && mod.hubOwner.value" :title="t('settings.data.moduleTitle')" :description="t('settings.data.moduleDescription')">
    <p v-if="error" class="spage__err" role="alert">{{ error }}</p>
    <div>
      <SettingRow :label="t('settings.data.moduleOn')" :hint="mod.on.value ? '' : t('settings.data.moduleOffHint')">
        <UiSwitch :model-value="mod.on.value" :disabled="busy" :aria-label="t('settings.data.moduleOn')" @update:model-value="run(() => mod.set($event))" />
      </SettingRow>
      <SettingRow
        v-if="mod.bytes.value"
        :label="t('settings.data.moduleStored')"
        :hint="t(mod.on.value ? 'settings.data.moduleStoredOn' : 'settings.data.moduleStoredOff', { size: bytesText(mod.bytes.value) })"
      >
        <UiButton v-if="!asking" variant="ghost" size="sm" @click="asking = true"><Trash2 />{{ t('settings.data.moduleDrop') }}</UiButton>
        <template v-else>
          <UiButton variant="quiet" size="sm" @click="asking = false">{{ t('common.cancel') }}</UiButton>
          <UiButton variant="primary" size="sm" class="drop" :disabled="busy" @click="drop">{{ t('settings.data.moduleDropConfirm') }}</UiButton>
        </template>
      </SettingRow>
    </div>
  </SettingsSection>
</template>

<style scoped src="../../views/settings/page.css"></style>
<style scoped>
.drop.drop {
  background: var(--status-crit);
}
</style>
