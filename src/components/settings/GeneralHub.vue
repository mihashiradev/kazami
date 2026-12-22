<script setup>
import { computed } from 'vue'
import { useHub } from '@backend/hub'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useLoad } from '@/composables/useAction'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Hub: version, addresses for programs and agents, how much space the data takes
const hub = useHub()
const { failed } = useLoad(hub.load)

const endpoints = computed(() => {
  const e = hub.endpoints.value
  return [
    { label: t('settings.general.epUi'), value: e.url },
    { label: 'Prometheus remote_write', value: e.remoteWrite },
    { label: 'OTLP HTTP', value: e.otlpHttp },
    { label: 'OTLP gRPC', value: e.otlpGrpc },
    { label: t('settings.general.epAgent'), value: e.agentImage },
  ].filter((x) => x.value)
})
</script>

<template>
  <SettingsSection :title="t('settings.general.hubTitle')">
    <template #description>
      <span class="hub__state"><UiStatusDot status="ok" /> {{ t('settings.general.hubRunning', { version: hub.version.value }) }}<template v-if="hub.since.value"> · {{ t('settings.general.hubSince', { when: stamp(hub.since.value) }) }}</template></span>
    </template>
    <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
    <p v-else-if="hub.sizes.value" class="spage__muted tnum">{{ hub.sizes.value }}</p>
    <ul class="spage__list">
      <li v-for="e in endpoints" :key="e.label" class="hub__ep">
        <span>{{ e.label }}</span>
        <code>{{ e.value }}</code>
        <UiCopyButton :text="e.value" compact />
      </li>
    </ul>
  </SettingsSection>
</template>

<style scoped src="../../views/settings/page.css"></style>
<style scoped>
.hub__state {
  display: inline-flex;
  align-items: center;
  gap: 7px;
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
