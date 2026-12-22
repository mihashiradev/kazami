<script setup>
import { computed, ref } from 'vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction } from '@/composables/useAction'
import { t } from '@/i18n'

// Downsampling of old metrics. The original points cannot be brought back, so the hub asks to confirm (confirm_required)
const props = defineProps({ store: { type: Object, required: true } })
const d = props.store.downsample

const DAYS = [3, 7, 14, 30]
const afterOptions = computed(() => [...new Set([...DAYS, d.afterDays])].sort((a, b) => a - b).map((n) => ({ value: n, label: t('settings.data.after', { n }) })))
const stepOptions = [
  { value: '5m', label: t('settings.data.step5m') },
  { value: '1h', label: t('settings.data.step1h') },
]

const saving = useAction()
const asking = ref(null) // { patch, text }: waiting for confirmation
const round = ref(0) // the list will not return to the saved value by itself, so after cancel we draw it again
function cancel() {
  asking.value = null
  round.value++
}
async function set(patch, confirm = false) {
  const saved = await saving.run(async () => {
    try {
      await props.store.saveDownsample(patch, confirm)
      asking.value = null
    } catch (e) {
      if (e.code !== 'confirm_required') throw e
      asking.value = { patch, text: e.message }
    }
  })
  if (!saved) cancel()
}
const field = (key) => computed({ get: () => d[key], set: (v) => set({ [key]: v }) })
const enabled = field('enabled')
const afterDays = field('afterDays')
const step = field('step')
const locked = computed(() => !props.store.canEdit.value || saving.busy.value)
</script>

<template>
  <SettingRow :label="t('settings.data.downsample')" :hint="t('settings.data.downsampleHint')">
    <UiSwitch v-model="enabled" :disabled="locked" />
  </SettingRow>
  <SettingRow v-if="enabled" :label="t('settings.data.when')" :hint="t('settings.data.whenHint')">
    <fieldset :key="round" class="plain down" :disabled="locked">
      <UiSelect v-model="afterDays" :options="afterOptions" size="sm" />
      <UiSelect v-model="step" :options="stepOptions" size="sm" />
    </fieldset>
  </SettingRow>
  <div v-if="asking" class="down__ask" role="alert">
    <p>{{ asking.text }}</p>
    <UiButton variant="primary" size="sm" :disabled="saving.busy.value" @click="set(asking.patch, true)">{{ t('settings.data.thin') }}</UiButton>
    <UiButton variant="ghost" size="sm" @click="cancel">{{ t('common.cancel') }}</UiButton>
  </div>
  <p v-if="saving.error.value" class="spage__err" role="alert">{{ saving.error.value }}</p>
</template>

<style scoped src="../../views/settings/page.css"></style>
<style scoped>
.down {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.down__ask {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  background: color-mix(in srgb, var(--status-warn) 12%, transparent);
}

.down__ask p {
  flex: 1 1 200px;
}
</style>
