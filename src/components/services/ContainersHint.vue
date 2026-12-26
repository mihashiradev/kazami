<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useOrgSettings } from '@backend/settings'
import { setWorkloads, workloads } from '@backend/workloads'
import UiButton from '@/components/ui/UiButton.vue'
import { useAction } from '@/composables/useAction'
import { usePreference } from '@/composables/usePreference'
import { DEMO } from '@/data/instance'
import { isSingleContainer } from '@/lib/services'
import { t } from '@/i18n'

// Every service is one container: the lists are almost the same. We offer once to put containers in the menu.
const props = defineProps({
  services: { type: Array, required: true }, // all services of the organization: the setting is shared for it
})
const route = useRoute()
const router = useRouter()
const { canEdit } = useOrgSettings()
const closed = usePreference('services.containersHintClosed', false)
// In the demo services have replicas and databases, so the hint is shown by the address /services?hint=1
const fits = computed(() => (DEMO && route.query.hint === '1') || (props.services.length > 0 && props.services.every(isSingleContainer)))
const shown = computed(() => fits.value && canEdit.value && !closed.value && workloads.value === 'services')

const { busy, error, run } = useAction()
async function choose() {
  if (!(await run(() => setWorkloads('containers')))) return
  closed.value = true
  router.push('/containers')
}
</script>

<template>
  <div v-if="shown" class="chint" role="note">
    <p>
      <b>{{ t('services.hint.title') }}</b>
      {{ t('services.hint.text') }}
      <span v-if="error" class="chint__error" role="alert">{{ error }}</span>
    </p>
    <div class="chint__actions">
      <UiButton size="sm" variant="primary" :disabled="busy" @click="choose">{{ t('services.hint.choose') }}</UiButton>
      <UiButton size="sm" variant="ghost" @click="closed = true">{{ t('services.hint.keep') }}</UiButton>
    </div>
  </div>
</template>

<style scoped>
.chint {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px 24px;
  margin-bottom: 20px;
  padding: 14px 16px;
  border-radius: 14px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.chint p {
  flex: 1 1 320px;
  max-width: 640px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.chint .chint__error {
  color: var(--crit-text);
}

.chint b {
  display: block;
  font-weight: 500;
  color: var(--color-ink-black);
}

.chint__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
