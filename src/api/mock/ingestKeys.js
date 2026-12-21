import { computed } from 'vue'
import { useSources } from '@/composables/useSources'
import { HUB, PROJECTS } from '@/data/mock'
import { t } from '@/i18n'

// The same ingest keys as in hub/ingestKeys.js, on the useSources demo data
const MIN = 60_000

export const endpoints = computed(() => ({ remoteWrite: `${HUB.url}/api/v1/write`, otlpHttp: HUB.otlpHttp, otlpGrpc: HUB.otlpGrpc }))
export const signals = ['metrics', 'logs']

export function useIngestKeys() {
  const src = useSources()
  return {
    keys: computed(() =>
      src.state.tokens.map((tk) => {
        const sources = src.tokenUsage.value[tk.id] ?? []
        const live = !tk.revoked && sources.some((s) => s.status !== 'stale')
        return {
          ...tk,
          createdAt: Date.parse(tk.createdAt),
          lastUsedAt: live ? Date.now() : tk.lastUsedMin == null ? null : Date.now() - tk.lastUsedMin * MIN,
          rejected: null,
          sources: sources.map(({ id, name }) => ({ id, name })),
        }
      }),
    ),
    projects: computed(() => PROJECTS),
    everywhere: computed(() => true),
    projectOf: (key) => PROJECTS.find((p) => p.id === key.project) ?? null,
    canEdit: () => true,
    hint: t('sources.tokens.hint'),
    noProjectHint: t('sources.tokenModal.noProjectHint'),
    load: async () => {},
    create: async (input) => src.createToken(input).secret,
    revoke: async (key) => src.revokeToken(key.id),
    remove: async (key) => src.removeToken(key.id),
  }
}
