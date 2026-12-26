// @ts-check
import { computed } from 'vue'
import { api } from '../client'
import { channelList } from './alerting'
import { useAuth } from './auth'
import { hosts, loadHosts } from './fleet'
import { INSTANCE } from './instance'
import { useProjects } from './projects'
import { can } from '@/lib/rbac'
import { sleep } from '@/lib/time'

// Connecting new hosts and sources
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const { projects } = useProjects()
/** A right in the project, or in the whole organization if there is no project */
const may = (area, project, level) =>
  project ? can({ perms: projects.value.find((p) => p.id === project)?.permissions }, area, level) : auth.allowed(area, level)

const POLL_MS = 2000
// The agent cannot send emails: it needs a mail server
const NOT_FOR_AGENT = ['email']

/** Add host wizard: addresses, projects, key and waiting for the first data */
export function useAddHost() {
  const areaOf = (source) => (source ? 'sources' : 'hosts')
  return {
    hub: computed(() => ({ url: INSTANCE.publicUrl, ...INSTANCE.endpoints })),
    // The hub takes OTLP/gRPC on its own port without TLS, while HTTP goes through the main address
    grpcTls: false,
    sourceTags: false, // source tags are set when linking: before the first data the source does not exist yet
    /** Projects that a host or source can be added to */
    projects: (source) => projects.value.filter((p) => may(areaOf(source), p.id, 'write')),
    /** Whether adding without a project is allowed */
    everywhere: (source) => auth.allowed(areaOf(source), 'write'),
    taken: (name) => hosts.value.some((h) => h.name === name.toLowerCase()),
    load: () => Promise.all([loadHosts(), channelList.read()]),
    /** Hub channels that can be given to an agent: their secrets go with them, so the right to change channels is needed */
    watchChannels: computed(() => (auth.allowed('notifications', 'write') ? channelList.items.value.filter((c) => c.enabled && !NOT_FOR_AGENT.includes(c.type)) : [])),
    /** Channels with their secrets as one word for KAZAMI_WATCH_CHANNELS */
    giveChannels: async (channels) => (await api('post', '/orgs/{org}/channels/give', { params: { org: org() }, body: { channels } })).value,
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
