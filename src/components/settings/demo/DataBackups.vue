<script setup>
import { computed } from 'vue'
import { CircleAlert, CircleCheck, DatabaseBackup, LoaderCircle } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import BackupStorage from '@/components/settings/BackupStorage.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { tr, useSettings } from '@/composables/useSettings'
import { t } from '@/i18n'
import { num } from '@/lib/format'
import { stamp } from '@/lib/time'
import { PROVIDERS, urlOf } from '@/data/s3'

// Hub backups: schedule, storage and history. Not connected on the hub yet
const st = useSettings()
const b = st.state.data.backups
const scheduleOptions = [
  { value: 'daily', label: t('settings.data.daily') },
  { value: 'weekly', label: t('settings.data.weekly') },
]
const keepOptions = [7, 14, 30, 60].map((n) => ({ value: n, label: t('settings.data.copies', n) }))
const providerName = computed(() => PROVIDERS.find((p) => p.id === b.storage.provider)?.name)
const toStorage = () => document.getElementById('backup-storage')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
const running = computed(() => b.history.some((h) => h.running))
</script>

<template>
  <SettingsSection :title="t('settings.data.backupsTitle')" :description="t('settings.data.backupsDescription')">
    <template #actions>
      <UiButton variant="ghost" size="sm" :disabled="running || !b.enabled" @click="st.backupNow()"><DatabaseBackup />{{ t('settings.data.backupNow') }}</UiButton>
    </template>
    <div>
      <SettingRow :label="t('settings.data.enable')">
        <UiSwitch v-model="b.enabled" />
      </SettingRow>
      <template v-if="b.enabled">
        <SettingRow :label="t('settings.data.schedule')" :hint="t('settings.data.scheduleHint')">
          <UiSegmented v-model="b.schedule" :options="scheduleOptions" size="sm" :label="t('settings.data.scheduleAria')" />
          <input v-model="b.time" class="k-input data__time tnum" type="time" />
        </SettingRow>
        <SettingRow :label="t('settings.data.where')" :hint="providerName" wide>
          <button type="button" class="data__where" @click="toStorage">
            <code>{{ urlOf(b.storage) }}</code>
            <span>{{ t('settings.data.configure') }}</span>
          </button>
        </SettingRow>
        <SettingRow :label="t('settings.data.keep')">
          <UiSelect v-model="b.keep" :options="keepOptions" size="sm" />
        </SettingRow>
      </template>
    </div>

    <ul class="spage__list">
      <li v-for="h in b.history" :key="h.id" class="bk" :class="{ 'is-err': h.ok === false }">
        <LoaderCircle v-if="h.running" :size="16" class="bk__icon is-spin" />
        <CircleCheck v-else-if="h.ok" :size="16" class="bk__icon is-ok" />
        <CircleAlert v-else :size="16" class="bk__icon is-warn" />
        <span class="bk__when tnum">{{ stamp(h.at) }}</span>
        <span class="bk__what">
          <template v-if="h.running">{{ t('settings.data.running') }}</template>
          <template v-else-if="h.retried">{{ t('settings.data.retried') }}</template>
          <template v-else-if="h.ok">{{ t('settings.data.ok') }}</template>
          <template v-else>{{ t('settings.data.failed') }}</template>
          <small v-if="h.error">{{ tr(h.error) }}</small>
        </span>
        <span class="bk__size tnum">{{ h.sizeGb ? t('format.gb', { n: num(h.sizeGb, 1) }) : '' }}</span>
      </li>
    </ul>
  </SettingsSection>

  <BackupStorage v-if="b.enabled" id="backup-storage" />
</template>

<style scoped src="../../../views/settings/page.css"></style>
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
  color: var(--color-slate-gray);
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
