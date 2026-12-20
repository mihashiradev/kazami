// Role model: resources, access levels and permission checks.
// A role sets a level for each resource: none means not visible, read means view, write means change.
// A role in the organization applies everywhere; a project can grant a separate role (project settings).
import { t } from '@/i18n'

export const LEVELS = [
  { value: 'none', label: t('rbac.levels.none'), short: '—' },
  { value: 'read', label: t('rbac.levels.read'), short: t('rbac.levels.read') },
  { value: 'write', label: t('rbac.levels.write'), short: t('rbac.levels.write') },
]
export const levelLabel = (v) => LEVELS.find((l) => l.value === v)?.label ?? v
const RANK = { none: 0, read: 1, write: 2 }

const resource = (key) => ({ key, label: t(`rbac.resources.${key}.label`), hint: t(`rbac.resources.${key}.hint`) })
export const RESOURCES = ['hosts', 'telemetry', 'dashboards', 'alerts', 'incidents', 'notifications', 'sources', 'ai', 'projects', 'users', 'org'].map(resource)

const all = (level) => Object.fromEntries(RESOURCES.map((r) => [r.key, level]))
const sys = (id, perms) => ({ id, name: t(`rbac.roles.${id}.name`), system: true, description: t(`rbac.roles.${id}.description`), perms })

export function systemRoles() {
  return [
    sys('owner', all('write')),
    sys('admin', all('write')),
    sys('editor', { ...all('write'), notifications: 'read', sources: 'read', projects: 'read', users: 'none', org: 'none' }),
    sys('viewer', { ...all('read'), sources: 'none', users: 'none', org: 'none' }),
  ]
}

/** Whether the role level is enough for the action: can(role, 'alerts', 'write') */
export const can = (role, resource, need = 'read') => RANK[role?.perms?.[resource] ?? 'none'] >= RANK[need]
