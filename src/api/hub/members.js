// @ts-check
import { computed, reactive } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { useProjects } from './projects'
import { savedAt } from './autosave'
import { systemRole } from '@/lib/rbac'

// The organization's people, invitations and roles
const auth = useAuth()
const params = () => ({ org: auth.org.value?.slug ?? '' })
/** Path to one person, invitation or role */
const at = ({ id }) => ({ ...params(), id })
const ms = (iso) => (iso ? Date.parse(iso) : null)

const userOf = (u) => {
  const seen = ms(u.lastSeenAt)
  return {
    ...u,
    name: u.name || u.email.split('@')[0],
    lastMin: seen == null ? null : Math.floor((Date.now() - seen) / 60000),
    invitedAt: ms(u.invitedAt),
    disabledAt: ms(u.disabledAt),
  }
}
const roleOf = ({ permissions, ...r }) => ({ ...r, ...(r.system ? systemRole(r.id) : {}), perms: permissions })

const state = reactive({
  users: /** @type {ReturnType<typeof userOf>[]} */ ([]),
  roles: /** @type {any[]} */ ([]),
  sso: { enabled: false, jit: false, domains: /** @type {string[]} */ ([]) },
  mfa: 'off',
  loaded: false,
})

export async function loadMembers() {
  const org = auth.allowed('org')
  const [users, roles, sso, security] = await Promise.all([
    api('get', '/orgs/{org}/users', { params: params() }),
    api('get', '/orgs/{org}/roles', { params: params() }),
    org ? api('get', '/orgs/{org}/settings/sso', { params: params() }) : null,
    org ? api('get', '/orgs/{org}/settings/security', { params: params() }) : null,
  ])
  state.users = users.items.map(userOf)
  state.roles = roles.items.map(roleOf)
  if (sso) state.sso = { enabled: sso.enabled, jit: sso.jit, domains: sso.domains }
  if (security) state.mfa = security.mfa
  state.loaded = true
}

let queue = Promise.resolve()
const me = () => auth.user.value?.id
const isOwner = () => auth.role.value?.id === 'owner'
const isLastOwner = (u) => u.role === 'owner' && u.status === 'active' && state.users.filter((x) => x.role === 'owner' && x.status === 'active').length === 1
const replace = (fresh) => {
  const { invitedBy, ...rest } = userOf(fresh)
  const u = state.users.find((x) => x.id === fresh.id)
  if (u) Object.assign(u, rest)
  savedAt.value = Date.now()
}
const patchUser = async (u, body) => replace(await api('patch', '/orgs/{org}/users/{id}', { params: at(u), body }))

export function useMembers() {
  const { projects } = useProjects()
  const roleById = (id) => state.roles.find((r) => r.id === id) ?? null
  return {
    state,
    load: loadMembers,
    canEdit: computed(() => auth.allowed('users', 'write')),
    roleById,
    roleName: (id) => roleById(id)?.name ?? id,
    projectsOf: (u) => projects.value.filter((p) => p.members.some((m) => m.id === u.id)),
    needsMfa: (u) => state.mfa === 'all' || (state.mfa === 'admins' && ['owner', 'admin'].includes(u.role)),

    // ——— Users ———
    isSelf: (u) => u.id === me(),
    isLastOwner,
    /** Only owners appoint and remove owners */
    canManage: (u) => !isLastOwner(u) && (u.role !== 'owner' || isOwner()),
    /** An invitation's role does not change: it is revoked and sent again */
    canSetRole: (u) => u.status === 'active' && !isLastOwner(u) && (u.role !== 'owner' || isOwner()),
    /** Roles that can be granted */
    giveable: computed(() => state.roles.filter((r) => r.id !== 'owner' || isOwner())),
    /** @returns {Promise<any[]>} invitations; url is the link if the email did not go out */
    async invite({ emails, role, projects: ids }) {
      const inProject = /** @type {'admin' | 'editor' | 'viewer'} */ (['admin', 'editor', 'viewer'].includes(role) ? role : 'viewer')
      const { items } = await api('post', '/orgs/{org}/invites', { params: params(), body: { emails, role, projects: ids.map((id) => ({ id, role: inProject })) } })
      await Promise.all([loadMembers(), ids.length ? useProjects().load() : null])
      return items
    },
    async resend(u) {
      const item = await api('post', '/orgs/{org}/invites/{id}/resend', { params: at(u) })
      u.invitedAt = Date.now()
      return [item]
    },
    async setRole(u, role) {
      await patchUser(u, { role })
      state.roles = (await api('get', '/orgs/{org}/roles', { params: params() })).items.map(roleOf)
      if (u.id === me()) await auth.reload()
    },
    setStatus: (u, status) => patchUser(u, { status }),
    async remove(u) {
      if (u.status === 'invited') await api('delete', '/orgs/{org}/invites/{id}', { params: at(u) })
      else await api('delete', '/orgs/{org}/users/{id}', { params: at(u) })
      await Promise.all([loadMembers(), useProjects().load()])
    },
    async resetMfa(u) {
      await api('post', '/orgs/{org}/users/{id}/reset-mfa', { params: at(u) })
      u.mfa = false
    },

    // ——— Roles ———
    async createRole({ name, from }) {
      const role = roleOf(await api('post', '/orgs/{org}/roles', { params: params(), body: { name, from } }))
      state.roles.push(role)
      return role
    },
    /** patch: { name, description, perms: { section: level } } */
    async updateRole(role, { perms, ...patch }) {
      const before = perms && Object.fromEntries(Object.keys(perms).map((k) => [k, role.perms[k]]))
      Object.assign(role.perms, perms) // the cell changes at once, a refusal puts it back
      const body = { ...patch, ...(perms && { permissions: perms }) }
      // Quick clicks go in turn: each needs the version after the previous one
      const sent = queue.then(async () => {
        role.version = (await api('patch', '/orgs/{org}/roles/{id}', { params: at(role), body, version: role.version })).version
      })
      queue = sent.catch(() => {})
      try {
        await sent
        savedAt.value = Date.now()
        if (role.id === auth.role.value?.id) await auth.reload()
      } catch (e) {
        Object.assign(role.perms, before)
        if (e.code === 'version_mismatch') await loadMembers()
        throw e
      }
    },
    async removeRole(role) {
      await api('delete', '/orgs/{org}/roles/{id}', { params: at(role) })
      await loadMembers()
    },
  }
}
