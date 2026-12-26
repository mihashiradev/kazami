import { computed } from 'vue'
import { HOSTS, HUB, PROJECTS } from '@/data/mock'
import { useAlerting } from './alerting'
import { sleep } from '@/lib/time'

// Demo wizard for adding a host: the key looks real, and the data "arrives" by itself
export function useAddHost() {
  const { state } = useAlerting()
  return {
    hub: computed(() => ({ url: HUB.url, otlpHttp: HUB.otlpHttp, otlpGrpc: HUB.otlpGrpc, agentImage: HUB.agentImage })),
    grpcTls: true,
    sourceTags: true,
    projects: () => PROJECTS,
    everywhere: () => false,
    taken: (name) => HOSTS.some((h) => h.id === name),
    load: async () => {},
    watchChannels: computed(() => state.channels.filter((c) => c.enabled && c.type !== 'email')),
    giveChannels: async (ids) => btoa(JSON.stringify(ids.map((id) => ({ id, secret: 'demo' })))).replaceAll('=', ''),
    async createKey() {
      const bytes = crypto.getRandomValues(new Uint8Array(18))
      return { id: 'demo', token: `kz_ing_${Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')}` }
    },
    discardKey: async () => {},
    async waitFor(id, { signal }) {
      await sleep(3200)
      return !signal.aborted
    },
  }
}
