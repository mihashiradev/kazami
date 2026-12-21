import { computed, reactive, toRef } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { useProjects } from '@/composables/useProjects'
import { useSettings } from '@/composables/useSettings'

// The same people and roles as in hub/members.js, on the useSettings demo data
export function useMembers() {
  const st = useSettings()
  const pr = useProjects()
  const auth = useAuth()
  const isOwner = () => auth.role.value?.id === 'owner'
  const mine = (u) => !st.isLastOwner(u) && (u.role !== 'owner' || isOwner())
  const state = reactive({ users: toRef(st.state, 'users'), roles: computed(() => st.state.roles.map((r) => ({ ...r, users: st.usersWithRole(r.id) }))), sso: toRef(st.state, 'sso') })
  const original = (r) => st.roleById(r.id)
  return {
    state,
    load: async () => {},
    canEdit: computed(() => auth.allowed('users', 'write')),
    roleById: st.roleById,
    roleName: st.roleName,
    projectsOf: (u) => pr.projects.value.filter((p) => p.members.some((m) => m.email === u.email)),
    needsMfa: (u) => st.state.security.mfa === 'all' || (st.state.security.mfa === 'admins' && ['owner', 'admin'].includes(u.role)),

    isSelf: (u) => u.id === auth.user.value?.id,
    isLastOwner: st.isLastOwner,
    canManage: mine,
    canSetRole: (u) => u.status !== 'disabled' && mine(u),
    giveable: computed(() => st.state.roles.filter((r) => r.id !== 'owner' || isOwner())),
    async invite({ emails, role, projects }) {
      // A project has no custom organization roles: take the closest system one
      const inProject = ['admin', 'editor', 'viewer'].includes(role) ? role : 'viewer'
      for (const email of emails) {
        st.invite({ email, role })
        for (const p of projects) pr.invite(p, { email, role: inProject })
      }
      return emails.map((email) => ({ id: email, email, sent: true }))
    },
    async resend(u) {
      st.resend(u)
      return [{ id: u.id, email: u.email, sent: true }]
    },
    setRole: async (u, role) => st.setRole(u, role),
    setStatus: async (u, status) => st.setStatus(u, status),
    async remove(u) {
      for (const p of pr.projects.value) if (p.members.some((m) => m.email === u.email)) pr.removeMember(p.id, u.email)
      st.removeUser(u)
    },
    resetMfa: async (u) => st.resetMfa(u),

    createRole: async (input) => st.createRole(input),
    async updateRole(role, { perms, ...patch }) {
      Object.assign(original(role), patch)
      for (const [area, level] of Object.entries(perms ?? {})) st.setPerm(original(role), area, level)
    },
    removeRole: async (role) => st.removeRole(original(role)),
  }
}
