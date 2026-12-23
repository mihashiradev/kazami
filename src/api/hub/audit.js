// @ts-check
import { computed } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { usePages } from './list'
import { loadMembers, useMembers } from './members'
import { AUDIT_GROUPS } from '@/lib/audit'
import { systemRole } from '@/lib/rbac'
import { t } from '@/i18n'

// The organization's audit log
const auth = useAuth()
const slug = () => auth.org.value?.slug ?? ''

// The log holds the id of a system role or the name of a custom one
/** @param {any} p */
const paramsOf = (p) => ({
  ...p,
  ...(p?.role && { role: systemRole(p.role)?.name ?? p.role }),
  ...(p?.reason && { why: p.detail ?? t(`settings.auditWhy.${p.reason}`) }),
})

export const auditOf = (a) => ({
  id: a.id,
  at: Date.parse(a.at),
  by: a.actorName || t('auth.system'),
  who: a.actorKind === 'system' ? 'system' : a.actorId,
  token: a.actorKind === 'token',
  ip: a.ip,
  action: t(`settings.audit.${a.action}`, paramsOf(a.params)),
  target: a.targetName === a.actorName ? '' : a.targetName,
  changes: Object.entries(a.diff ?? {}).map(([field, { from, to }]) => ({ field, from, to })),
})

/** @param {() => { who: string, group: string, from: number | null, to: number | null }} filter */
export function useAudit(filter) {
  const { state } = useMembers()
  if (auth.allowed('users') && !state.loaded) loadMembers().catch(() => {})
  const query = () => {
    const { who, group, from, to } = filter()
    return { ...(who && { actor: who }), ...(group && { action: AUDIT_GROUPS[group].join(',') }), ...(from && { from }), ...(to && { to }) }
  }
  const pages = usePages(
    () => JSON.stringify(query()),
    [],
    async (cursor) => {
      const page = await api('get', '/orgs/{org}/audit', { params: { org: slug() }, query: { limit: 50, ...query(), ...(cursor && { cursor }) } })
      return { ...page, items: page.items.map(auditOf) }
    },
  )
  return {
    ...pages,
    canRead: computed(() => auth.allowed('org')),
    people: computed(() => state.users.filter((u) => u.status !== 'invited').map((u) => ({ value: u.id, label: u.name }))),
    file: computed(() => ({ href: `/api/v1/orgs/${slug()}/audit.csv?${new URLSearchParams(Object.entries(query()).map(([k, v]) => [k, String(v)]))}`, name: `audit-${slug()}.csv` })),
  }
}
