// @ts-check
import { computed, ref } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { INSTANCE } from './instance'
import { useProjects } from './projects'
import { sourceList, sourcesByKey } from './sourceList'
import { can } from '@/lib/rbac'
import { t } from '@/i18n'

// Ingest keys: programs use them to send metrics to the hub
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const ms = (iso) => (iso ? Date.parse(iso) : null)

/** Where programs send data */
export const endpoints = computed(() => INSTANCE.endpoints)
/** What the hub accepts over OTLP */
export const signals = ['metrics', 'logs']

export function useIngestKeys() {
  const { projects } = useProjects()
  sourceList.use()
  const everywhere = computed(() => auth.allowed('sources', 'write'))
  const keyOf = (k) => ({
    ...k,
    createdAt: ms(k.createdAt),
    lastUsedAt: ms(k.lastUsedAt),
    revoked: !!k.revokedAt,
    rejected: k.rejected && { ...k.rejected, at: ms(k.rejected.at) },
  })
  const keys = ref(/** @type {ReturnType<typeof keyOf>[]} */ ([]))

  return {
    /** An agent key is about hosts, it has no sources */
    keys: computed(() => keys.value.map((k) => ({ ...k, sources: k.kind === 'agent' ? null : (sourcesByKey.value[k.id] ?? []) }))),
    /** Projects that a key can be issued for */
    projects: computed(() => projects.value.filter((p) => can({ perms: p.permissions }, 'sources', 'write'))),
    /** Whether a key without a project can be issued */
    everywhere,
    projectOf: (key) => projects.value.find((p) => p.id === key.project) ?? null,
    canEdit(key) {
      const area = key.kind === 'agent' ? 'hosts' : 'sources'
      return key.project ? can({ perms: projects.value.find((p) => p.id === key.project)?.permissions }, area, 'write') : auth.allowed(area, 'write')
    },
    hint: t('sources.tokens.hint'),
    noProjectHint: t('sources.tokenModal.noProjectHint'),

    async load() {
      keys.value = (await api('get', '/orgs/{org}/ingest-keys', { params: { org: org() } })).items.map(keyOf)
    },
    /** @returns {Promise<string>} the whole key — the hub gives it out once */
    async create({ name, project }) {
      const { token, ...key } = await api('post', '/orgs/{org}/ingest-keys', { params: { org: org() }, body: { name, ...(project && { project }) } })
      keys.value.unshift(keyOf(key))
      return token
    },
    async revoke(key) {
      await api('post', '/orgs/{org}/ingest-keys/{id}/revoke', { params: { org: org(), id: key.id } })
      keys.value = keys.value.map((k) => (k.id === key.id ? { ...k, revoked: true } : k))
    },
    async remove(key) {
      await api('delete', '/orgs/{org}/ingest-keys/{id}', { params: { org: org(), id: key.id } })
      keys.value = keys.value.filter((k) => k.id !== key.id)
    },
  }
}
