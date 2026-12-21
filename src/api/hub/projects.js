// @ts-check
import { computed, reactive, ref, watch, watchEffect } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { can } from '@/lib/rbac'
import { roleLabel } from '@/lib/projectOptions'

// The organization's projects: info, team, retention
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const ms = (iso) => (iso ? Date.parse(iso) : null)

const memberOf = (m) => {
  const seen = ms(m.lastSeenAt)
  return { ...m, name: m.name || m.email.split('@')[0], lastMin: seen == null ? null : Math.floor((Date.now() - seen) / 60000) }
}
const projectOf = (p) => ({ ...p, createdAt: ms(p.createdAt), members: p.members.map(memberOf) })

const hostsIn = reactive(/** @type {Record<string, number>} */ ({})) // how many hosts are in the projects that were opened

const list = ref(/** @type {ReturnType<typeof projectOf>[]} */ ([]))
const ready = ref(false)
const byId = (id) => list.value.find((p) => p.id === id) ?? null

/** @param {(p: ReturnType<typeof projectOf>) => void} edit */
function edited(id, edit) {
  const p = byId(id)
  if (p) edit(p)
}

async function load() {
  list.value = (await api('get', '/orgs/{org}/projects', { params: { org: org() } })).items.map(projectOf)
  ready.value = true
}
watch(
  () => !auth.mustSetupMfa.value && auth.org.value?.id,
  (id) => {
    if (id) load().catch(() => {})
    else (list.value = []), (ready.value = false)
  },
  { immediate: true },
)

// "My projects" in the profile
watchEffect(() => {
  auth.projects.value = list.value.filter((p) => p.role).map((p) => ({ id: p.id, name: p.name, letter: p.letter, tint: p.tint, role: roleLabel(p.role) }))
})

const inOrg = (level) => auth.allowed('projects', level)

export function useProjects() {
  return {
    projects: list,
    ready,
    load,
    byId,
    canCreate: computed(() => inOrg('write')),
    canEdit: (p) => can({ perms: p.permissions }, 'projects', 'write'),
    /** A project is deleted and owners are appointed by its owner and those who manage all projects */
    owns: (p) => inOrg('write') || p.role === 'owner',

    async create({ name, tint, description = '' }) {
      const p = await api('post', '/orgs/{org}/projects', { params: { org: org() }, body: { name, tint, description } })
      list.value.push(projectOf(p))
      return p.id
    },
    /** Without confirm the hub refuses to shorten retention: confirm_required */
    async update(p, { retentionDays, ...patch }, confirm = false) {
      const body = { ...patch, ...(confirm && { confirm }), ...(retentionDays !== undefined && { retentionDays: retentionDays ?? 0 }) }
      const fresh = await api('patch', '/orgs/{org}/projects/{id}', { params: { org: org(), id: p.id }, body, version: p.version }).catch(async (e) => {
        if (e.code === 'version_mismatch') await load() // someone else changed the project — show their version
        throw e
      })
      edited(p.id, (x) => Object.assign(x, projectOf(fresh)))
    },
    /** A project with hosts cannot be deleted */
    canRemove: (p) => !hostsIn[p.id],
    async remove(p, name) {
      await api('delete', '/orgs/{org}/projects/{id}', { params: { org: org(), id: p.id }, body: { name } })
      list.value = list.value.filter((x) => x.id !== p.id)
    },

    // ——— Team ———
    /** Returns an invitation if the person is not in the organization yet */
    async invite(p, { email, role }) {
      const r = await api('post', '/orgs/{org}/projects/{id}/members', { params: { org: org(), id: p.id }, body: { email, role } })
      edited(p.id, (x) => x.members.push(memberOf(r.member)))
      return r.invite
    },
    async setRole(p, m, role) {
      const fresh = await api('patch', '/orgs/{org}/projects/{id}/members/{userId}', { params: { org: org(), id: p.id, userId: m.id }, body: { role } })
      edited(p.id, (x) => (x.members = x.members.map((y) => (y.id === m.id ? memberOf(fresh) : y))))
      if (m.id === auth.user.value?.id) await load() // your own rights changed together with the role
    },
    async removeMember(p, m) {
      await api('delete', '/orgs/{org}/projects/{id}/members/{userId}', { params: { org: org(), id: p.id, userId: m.id } })
      edited(p.id, (x) => (x.members = x.members.filter((y) => y.id !== m.id)))
      if (m.id === auth.user.value?.id) await load()
    },
    isLastOwner: (p, m) => m.role === 'owner' && !m.invited && p.members.filter((x) => x.role === 'owner' && !x.invited).length === 1,
  }
}

// Hosts and alerts will appear together with their sections
/** Project summary: () => (id) => summary | null */
export const useProjectSummary = () => () => null
/** What the project takes up and what it affects */
export function useProjectUsage(id) {
  const usage = ref(/** @type {any} */ (null))
  watch(
    () => [id(), byId(id())?.retentionDays],
    async ([project]) => {
      const u = await api('get', '/orgs/{org}/projects/{id}/usage', { params: { org: org(), id: project } }).catch(() => null)
      if (project !== id()) return
      if (u) hostsIn[project] = u.hosts
      usage.value = u && { series: u.series, bytes: u.metricsBytes, days: u.retentionDays, hosts: u.hosts, keys: u.keys, keysTo: '/sources' }
    },
    { immediate: true },
  )
  return usage
}
/** Header parts needed only by sections with data */
export const projectTools = {}
