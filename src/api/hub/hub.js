// @ts-check
import { computed, shallowRef } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { INSTANCE } from './instance'
import { bytesText } from '@/lib/format'
import { t } from '@/i18n'

// The hub itself: everyone sees the addresses, hub owners see the data version and disk space
export function useHub() {
  const { hubOwner } = useAuth()
  const status = shallowRef(/** @type {any} */ (null))
  return {
    version: computed(() => INSTANCE.version),
    endpoints: computed(() => ({ url: INSTANCE.publicUrl, ...INSTANCE.endpoints })),
    since: computed(() => (status.value ? Date.parse(status.value.startedAt) : null)),
    sizes: computed(() => {
      const s = status.value
      if (!s) return ''
      return t('settings.general.hubSizes', { metrics: bytesText(s.metricsBytes), logs: bytesText(s.logsBytes), settings: bytesText(s.settingsBytes), free: bytesText(s.diskFree), total: bytesText(s.diskTotal) })
    }),
    // Updates and log: for hub owners only, empty for others
    updates: computed(() => status.value?.updates ?? null),
    async checkUpdates() {
      const updates = await api('post', '/instance/update-check')
      status.value = { ...status.value, updates }
    },
    logLevel: computed(() => status.value?.logLevel ?? ''),
    async setLogLevel(level) {
      await api('patch', '/instance/log-level', { body: { level } })
      status.value = { ...status.value, logLevel: level }
    },
    async load() {
      if (hubOwner.value) status.value = await api('get', '/instance/status')
    },
  }
}
