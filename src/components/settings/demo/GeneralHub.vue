<script setup>
import { ref } from 'vue'
import { CheckCircle2, RefreshCw } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { HUB } from '@/data/mock'
import { t } from '@/i18n'

// Hub details and updates: only in the demo for now
const endpoints = [
  { label: t('settings.general.epUi'), value: HUB.url },
  { label: 'OTLP gRPC', value: HUB.otlpGrpc },
  { label: 'OTLP HTTP', value: HUB.otlpHttp },
  { label: t('settings.general.epAgent'), value: HUB.agentImage },
]
const update = ref(null) // null | checking | latest
function checkUpdates() {
  update.value = 'checking'
  setTimeout(() => (update.value = 'latest'), 1200)
}
</script>

<template>
  <SettingsSection :title="t('settings.general.hubTitle')">
    <template #description>
      <span class="hub__state"><UiStatusDot status="ok" /> {{ t('settings.general.hubRunning', { version: HUB.version }) }} · {{ t('settings.general.services', HUB.services) }} · TSDB {{ t('format.gb', { n: HUB.tsdbGb }) }}</span>
    </template>
    <template #actions>
      <UiButton variant="ghost" size="sm" :disabled="update === 'checking'" @click="checkUpdates">
        <RefreshCw :class="{ 'is-spin': update === 'checking' }" />{{ t('settings.general.checkUpdates') }}
      </UiButton>
    </template>
    <p v-if="update === 'latest'" class="hub__latest"><CheckCircle2 :size="15" />{{ t('settings.general.latest', { version: HUB.version }) }}</p>
    <ul class="spage__list">
      <li v-for="e in endpoints" :key="e.label" class="hub__ep">
        <span>{{ e.label }}</span>
        <code>{{ e.value }}</code>
        <UiCopyButton :text="e.value" compact />
      </li>
    </ul>
  </SettingsSection>
</template>

<style scoped src="../../../views/settings/page.css"></style>
<style scoped>
.hub__state {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.hub__latest {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: var(--status-ok);
}

.hub__ep {
  display: grid;
  grid-template-columns: 150px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 10px 10px 10px 16px;
  font-size: 13px;
}

.hub__ep > span {
  color: var(--color-slate-gray);
}

.hub__ep code {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.is-spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@container (max-width: 560px) {
  .hub__ep {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .hub__ep > span {
    grid-column: 1 / -1;
    font-size: 12px;
  }
}
</style>
