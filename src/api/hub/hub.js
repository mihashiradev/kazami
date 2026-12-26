// @ts-check
import { computed, ref, shallowRef } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { savedAt } from './autosave'
import { INSTANCE } from './instance'
import { tracesOn } from './traces'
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
      return t('settings.general.hubSizes', { metrics: bytesText(s.metricsBytes), logs: bytesText(s.logsBytes), traces: bytesText(s.tracesBytes), settings: bytesText(s.settingsBytes), free: bytesText(s.diskFree), total: bytesText(s.diskTotal) })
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

/** Trace intake on the whole hub */
export function useTracesModule() {
  const auth = useAuth()
  const bytes = ref(0)
  const load = async () => {
    if (auth.hubOwner.value) bytes.value = (await api('get', '/instance/status')).tracesBytes
  }
  return {
    hubOwner: auth.hubOwner,
    on: tracesOn,
    bytes,
    load,
    async set(on) {
      await api('patch', '/instance/modules', { body: { traces: on } })
      await auth.reload() // the section appears in the menu and disappears from it
      savedAt.value = Date.now()
    },
    async drop() {
      await api('delete', '/instance/traces')
      await load()
    },
  }
}
