// @ts-check
import { computed, ref, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { INSTANCE } from './instance'
import { useProjects } from './projects'
import { can } from '@/lib/rbac'
import { sleep } from '@/lib/time'

// Hosts with agents and connecting new ones
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const ms = (iso) => (iso ? Date.parse(iso) : null)

const hostOf = (h) => ({ ...h, lastSeenAt: Date.parse(h.lastSeenAt), lastMetricsAt: ms(h.lastMetricsAt), bootAt: ms(h.bootAt) })
const hosts = ref(/** @type {ReturnType<typeof hostOf>[]} */ ([]))
watch(
  () => auth.org.value?.id,
  () => (hosts.value = []),
)

async function load() {
  hosts.value = (await api('get', '/orgs/{org}/hosts', { params: { org: org() } })).items.map(hostOf)
}

const { projects } = useProjects()
/** A right in the project, or in the whole organization if there is no project */
const may = (area, project, level) =>
  project ? can({ perms: projects.value.find((p) => p.id === project)?.permissions }, area, level) : auth.allowed(area, level)

/** List of hosts. In the demo a full screen on data in the browser replaces it */
export function useHosts() {
  return {
    hosts,
    load,
    projectOf: (h) => projects.value.find((p) => p.id === h.project) ?? null,
    canEdit: (h) => may('hosts', h.project, 'write'),
    async remove(h) {
      await api('delete', '/orgs/{org}/hosts/{id}', { params: { org: org(), id: h.name } })
      hosts.value = hosts.value.filter((x) => x.id !== h.id)
    },
  }
}

const POLL_MS = 2000

/** Add host wizard: addresses, projects, key and waiting for the first data */
export function useAddHost() {
  const areaOf = (source) => (source ? 'sources' : 'hosts')
  return {
    hub: computed(() => ({ url: INSTANCE.publicUrl, ...INSTANCE.endpoints })),
    // The hub takes OTLP/gRPC on its own port without TLS, while HTTP goes through the main address
    grpcTls: false,
    sourceTags: false, // source tags will appear together with the list of sources
    /** Projects that a host or source can be added to */
    projects: (source) => projects.value.filter((p) => may(areaOf(source), p.id, 'write')),
    /** Whether adding without a project is allowed */
    everywhere: (source) => auth.allowed(areaOf(source), 'write'),
    taken: (name) => hosts.value.some((h) => h.name === name.toLowerCase()),
    load,
    async createKey({ source, name, project }) {
      const body = { kind: source ? 'source' : 'agent', name: `${source ? 'otlp' : 'agent'}: ${name}`.slice(0, 60), ...(project && { project }) }
      const { id, token } = await api('post', '/orgs/{org}/ingest-keys', { params: { org: org() }, body })
      return { id, token }
    },
    /** A key that was never needed: the wizard options were changed */
    async discardKey(id) {
      const params = { org: org(), id }
      const { usedAt } = await api('get', '/orgs/{org}/ingest-keys/{id}/first-seen', { params })
      if (usedAt) return // it has already been used
      await api('post', '/orgs/{org}/ingest-keys/{id}/revoke', { params })
      await api('delete', '/orgs/{org}/ingest-keys/{id}', { params })
    },
    /** Waits for the first data with this key: seen — the agent has appeared, no metrics yet */
    async waitFor(id, { source, signal, seen }) {
      while (!signal.aborted) {
        // The connection to the hub may drop: just ask again
        const r = await api('get', '/orgs/{org}/ingest-keys/{id}/first-seen', { params: { org: org(), id }, signal }).catch(() => null)
        if (r?.host) seen(r.host)
        if (r && (source ? r.usedAt : r.metricsAt)) return true
        await sleep(POLL_MS)
      }
      return false
    },
  }
}
