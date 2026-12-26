<script setup>
import { computed } from 'vue'
import { CircleAlert, CircleCheck, DatabaseBackup, KeyRound, LoaderCircle } from 'lucide-vue-next'
import { useBackups } from '@backend/backups'
import { tracesOn } from '@backend/traces'
import BackupStorage from '@/components/settings/BackupStorage.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction, useLoad } from '@/composables/useAction'
import { ENV } from '@/data/instance'
import { PROVIDERS, urlOf } from '@/data/s3'
import { bytesText } from '@/lib/format'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Hub backups: schedule, storage and history. Data of all organizations, so only for hub owners
const store = useBackups()
const { plan, info } = store
const { ready, failed } = useLoad(store.load)
const start = useAction()

const scheduleOptions = [
  { value: 'daily', label: t('settings.data.daily') },
  { value: 'weekly', label: t('settings.data.weekly') },
]
const contentsOptions = [
  { value: 'all', label: t('settings.data.contentsAll') },
  { value: 'no_logs', label: t('settings.data.contentsNoLogs') },
  { value: 'settings', label: t('settings.data.contentsSettings') },
]
const contentsName = (v) => contentsOptions.find((o) => o.value === v)?.label ?? v
const keepOptions = computed(() => [...new Set([7, 14, 30, 60, plan.keep])].sort((a, b) => a - b).map((n) => ({ value: n, label: t('settings.data.copies', n) })))
const providerName = computed(() => PROVIDERS.find((p) => p.id === info.provider)?.name)
const running = computed(() => store.history.value.some((h) => h.state === 'running'))
const scheduleHint = computed(() => {
  const hint = t(plan.schedule === 'weekly' ? 'settings.data.weeklyHint' : 'settings.data.scheduleHint', { zone: info.timezone })
  return info.nextAt ? `${hint} ${t('settings.data.nextAt', { when: stamp(info.nextAt) })}` : hint
})
const toStorage = () => document.getElementById('backup-storage')?.scrollIntoView({ behavior: 'smooth', block: 'start' })

const titleOf = (h) => {
  if (h.state === 'running') return h.progress?.of ? t('settings.data.progress', { n: h.progress.stores, of: h.progress.of, sent: bytesText(h.progress.uploaded) }) : t('settings.data.running')
  if (h.state === 'failed') return t('settings.data.failed')
  return t(h.attempt > 1 ? 'settings.data.retried' : 'settings.data.ok')
}
</script>

<template>
  <SettingsSection v-if="!store.hubOwner.value" :title="t('settings.data.backupsTitle')" :description="t('settings.data.backupsDescription')">
    <p class="spage__muted">{{ t('settings.data.hubOwnersOnly') }}</p>
  </SettingsSection>
  <p v-else-if="failed" class="spage__err" role="alert">{{ failed }}</p>
  <template v-else-if="ready">
    <SettingsSection :title="t('settings.data.backupsTitle')" :description="t('settings.data.backupsDescription')">
      <template #actions>
        <UiButton variant="ghost" size="sm" :disabled="running || !info.configured || start.busy.value" @click="start.run(store.start)"><DatabaseBackup />{{ t('settings.data.backupNow') }}</UiButton>
      </template>
      <p v-if="start.error.value || store.planError.value" class="spage__err" role="alert">{{ start.error.value || store.planError.value }}</p>
      <div>
        <SettingRow :label="t('settings.data.enable')" :hint="info.configured ? '' : t('settings.data.noStorage')">
          <UiSwitch v-model="plan.enabled" :disabled="!info.configured" />
        </SettingRow>
        <SettingRow v-if="plan.enabled" :label="t('settings.data.schedule')" :hint="scheduleHint">
          <UiSegmented v-model="plan.schedule" :options="scheduleOptions" size="sm" :label="t('settings.data.scheduleAria')" />
          <input v-model="plan.time" class="k-input data__time tnum" type="time" :aria-label="t('settings.data.timeAria')" />
        </SettingRow>
        <template v-if="info.configured">
          <SettingRow :label="t('settings.data.contents')" :hint="t('settings.data.contentsHint')">
            <UiSegmented v-model="plan.contents" :options="contentsOptions" size="sm" :label="t('settings.data.contents')" />
          </SettingRow>
          <SettingRow v-if="plan.contents !== 'settings' && (tracesOn || plan.traces)" :label="t('settings.data.backupTraces')" :hint="t('settings.data.backupTracesHint')">
            <UiSwitch v-model="plan.traces" />
          </SettingRow>
          <SettingRow :label="t('settings.data.where')" :hint="providerName">
            <button type="button" class="data__where" @click="toStorage">
              <code>{{ urlOf(store.storage.form) }}</code>
              <span>{{ t('settings.data.configure') }}</span>
            </button>
          </SettingRow>
          <SettingRow :label="t('settings.data.keep')">
            <UiSelect v-model="plan.keep" :options="keepOptions" size="sm" />
          </SettingRow>
        </template>
      </div>

      <p v-if="info.configured" class="data__key"><KeyRound :size="15" />{{ t('settings.data.keyNote', { env: ENV.key }) }}</p>
    </SettingsSection>

    <SettingsSection v-if="info.configured" class="is-full" :title="t('settings.data.historyTitle')">
      <ul v-if="store.history.value.length" class="spage__list">
        <li v-for="h in store.history.value" :key="h.id" class="bk">
          <LoaderCircle v-if="h.state === 'running'" :size="16" class="bk__icon is-spin" />
          <CircleCheck v-else-if="h.state === 'ok' && !h.error" :size="16" class="bk__icon is-ok" />
          <CircleAlert v-else :size="16" class="bk__icon is-warn" />
          <span class="bk__when tnum">{{ stamp(h.at) }}</span>
          <span class="bk__what">
            <span>{{ titleOf(h) }}<template v-if="h.contents !== 'all'"> · {{ contentsName(h.contents) }}</template></span>
            <small v-if="h.error">{{ h.error }}</small>
          </span>
          <span v-if="h.state === 'ok'" class="bk__size tnum" :title="t('settings.data.sentHint')">{{ bytesText(h.bytes) }}<small>+{{ bytesText(h.uploaded) }}</small></span>
        </li>
      </ul>
      <p v-else class="spage__muted">{{ t('settings.data.historyEmpty') }}</p>
    </SettingsSection>

    <BackupStorage id="backup-storage" :store="store" />
  </template>
</template>

<style scoped src="../../views/settings/page.css"></style>
<style scoped>
.data__where {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  max-width: 100%;
  min-width: 0;
  font-size: 13px;
  text-align: left;
}

.data__where code {
  overflow: hidden;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.data__where span {
  flex: none;
  color: var(--color-slate-gray);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.data__where:hover span {
  color: var(--color-ink-black);
}

.data__time {
  width: 104px;
}

.bk {
  display: grid;
  grid-template-columns: auto 150px minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 10px 16px;
  font-size: 13px;
}

.bk__icon.is-ok {
  color: var(--status-ok);
}

.bk__icon.is-warn {
  color: var(--status-warn);
}

.bk__when {
  color: var(--color-slate-gray);
}

.bk__what {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.bk__what small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.bk__size {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}

.bk__size small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.data__key {
  display: flex;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.45;
  background: color-mix(in srgb, var(--status-warn) 12%, transparent);
}

.data__key svg {
  flex: none;
  margin-top: 2px;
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
  .bk {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .bk__when {
    grid-column: 2;
    grid-row: 2;
    font-size: 12px;
  }
}
</style>
