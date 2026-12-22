<script setup>
import { computed } from 'vue'
import { useHub } from '@backend/hub'
import SettingRow from '@/components/settings/SettingRow.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useAction, useLoad } from '@/composables/useAction'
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

// A new hub version: the hub does not install it itself, it only reports it
const check = useAction()
const update = computed(() => {
  const u = hub.updates.value
  if (!u) return ''
  if (!u.enabled) return t('settings.general.updOff')
  if (u.failed) return t('settings.general.updFailed')
  if (!u.checkedAt) return t('settings.general.updNever')
  // A build from source has no version number, there is nothing to compare with
  if (u.latest && !/^\d+\.\d+\.\d+/.test(hub.version.value)) return t('settings.general.updSources', { version: u.latest.version, when: stamp(Date.parse(u.latest.publishedAt)) })
  if (u.available) return t('settings.general.updNew', { version: u.latest.version, when: stamp(Date.parse(u.latest.publishedAt)) })
  return t(u.latest ? 'settings.general.updFresh' : 'settings.general.updNone', { when: stamp(Date.parse(u.checkedAt)) })
})

const level = useAction()
const levels = ['error', 'warn', 'info', 'debug'].map((value) => ({ value, label: t(`settings.general.log_${value}`) }))
</script>

<template>
  <SettingsSection :title="t('settings.general.hubTitle')">
    <template #description>
      <span class="hub__state"><UiStatusDot status="ok" /> {{ t('settings.general.hubRunning', { version: hub.version.value }) }}<template v-if="hub.since.value"> · {{ t('settings.general.hubSince', { when: stamp(hub.since.value) }) }}</template></span>
    </template>
    <p v-if="failed" class="spage__err" role="alert">{{ failed }}</p>
    <p v-else-if="hub.sizes.value" class="spage__muted tnum">{{ hub.sizes.value }}</p>
    <div v-if="update">
      <SettingRow :label="t('settings.general.updTitle')">
        <template #hint>
          <span role="status">{{ check.error.value || update }}</span>
          <a v-if="hub.updates.value.available" :href="hub.updates.value.latest.url" target="_blank" rel="noopener noreferrer" class="hub__link">{{ t('settings.general.updNotes') }}</a>
        </template>
        <UiButton v-if="hub.updates.value.enabled" variant="ghost" size="sm" :disabled="check.busy.value" @click="check.run(hub.checkUpdates)">{{ t('settings.general.updCheck') }}</UiButton>
      </SettingRow>
      <SettingRow :label="t('settings.general.logTitle')" :hint="level.error.value || t('settings.general.logHint')">
        <UiSelect :model-value="hub.logLevel.value" :options="levels" :disabled="level.busy.value" @update:model-value="(v) => level.run(() => hub.setLogLevel(v))" />
      </SettingRow>
    </div>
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

.hub__link {
  margin-left: 6px;
  color: var(--color-ink-black);
  text-decoration: underline;
  text-underline-offset: 2px;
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
