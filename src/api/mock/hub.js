import { computed, ref } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { useSettings } from '@/composables/useSettings'
import { HUB } from '@/data/mock'
import { HAS_TRACES } from '@/data/tracesMock'
import { bytesText } from '@/lib/format'
import { t } from '@/i18n'
import { checksOn, checksUsed } from './checks'
import { clustersOn } from './clusters'
import { TRACES_GB } from './settings'
import { tracesOn } from './traces'

// The same as in hub/hub.js, on demo data
const GB = 1024 ** 3
const st = useSettings()
const dropped = ref(false) // until the page is reloaded
const stored = computed(() => (HAS_TRACES && !dropped.value ? TRACES_GB * GB * st.state.data.retention.traces : 0))
const logLevel = ref('info')
const checkedAt = ref(new Date(Date.now() - 5 * 3_600_000).toISOString())
export const useHub = () => ({
  updates: computed(() => ({
    enabled: true, checkedAt: checkedAt.value, failed: false, available: true,
    latest: { version: '0.5.0', url: 'https://github.com/mihashiradev/kazami/releases', publishedAt: new Date(Date.now() - 2 * 86_400_000).toISOString() },
  })),
  checkUpdates: async () => void (checkedAt.value = new Date().toISOString()),
  logLevel,
  setLogLevel: async (level) => void (logLevel.value = level),
  version: computed(() => HUB.version),
  endpoints: computed(() => ({ url: HUB.url, remoteWrite: `${HUB.url}/api/v1/write`, otlpHttp: HUB.otlpHttp, otlpGrpc: HUB.otlpGrpc, agentImage: HUB.agentImage })),
  since: computed(() => Date.now() - 12 * 86_400_000),
  sizes: computed(() => t('settings.general.hubSizes', { metrics: bytesText(HUB.tsdbGb * GB), logs: bytesText(12.6 * GB), traces: bytesText(stored.value), settings: bytesText(0.03 * GB), free: bytesText(141 * GB), total: bytesText(240 * GB) })),
  load: async () => {},
})

export const useModules = () => ({
  hubOwner: computed(() => useAuth().user.value?.role === 'owner'),
  traces: tracesOn,
  checks: checksOn,
  clusters: clustersOn,
  bytes: stored,
  used: checksUsed,
  load: async () => {},
  async set(patch) {
    Object.assign(st.state.data, patch)
    st.log('settings.audit.modulesChanged')
  },
  async dropTraces() {
    dropped.value = true
    st.log('settings.audit.tracesDeleted')
  },
})
