import { computed } from 'vue'
import { HUB } from '@/data/mock'
import { bytesText } from '@/lib/format'
import { t } from '@/i18n'

// The same as in hub/hub.js, on demo data
const GB = 1024 ** 3
export const useHub = () => ({
  version: computed(() => HUB.version),
  endpoints: computed(() => ({ url: HUB.url, remoteWrite: `${HUB.url}/api/v1/write`, otlpHttp: HUB.otlpHttp, otlpGrpc: HUB.otlpGrpc, agentImage: HUB.agentImage })),
  since: computed(() => Date.now() - 12 * 86_400_000),
  sizes: computed(() => t('settings.general.hubSizes', { metrics: bytesText(HUB.tsdbGb * GB), logs: bytesText(12.6 * GB), settings: bytesText(0.03 * GB), free: bytesText(141 * GB), total: bytesText(240 * GB) })),
  load: async () => {},
})
