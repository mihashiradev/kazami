// Role model: resources, access levels and permission checks.
// A role sets a level for each resource: none means not visible, read means view, write means change.
// A role in the organization applies everywhere; a project can grant a separate role (project settings).
// The permission tables themselves come from the hub: rbac.generated.js is generated from internal/authz.
import { t } from '@/i18n'
import { AREAS, LEVEL_IDS, ORG_ROLES } from './rbac.generated'

export const LEVELS = [
  { value: 'none', label: t('rbac.levels.none'), short: '—' },
  { value: 'read', label: t('rbac.levels.read'), short: t('rbac.levels.read') },
  { value: 'write', label: t('rbac.levels.write'), short: t('rbac.levels.write') },
]
export const levelLabel = (v) => LEVELS.find((l) => l.value === v)?.label ?? v
const RANK = Object.fromEntries(LEVEL_IDS.map((id, i) => [id, i]))

const resource = (key) => ({ key, label: t(`rbac.resources.${key}.label`), hint: t(`rbac.resources.${key}.hint`) })
export const RESOURCES = AREAS.map(resource)

/** A system role in the interface language; custom roles get their name and description from the hub */
export const systemRole = (id) =>
  ORG_ROLES[id] && { id, name: t(`rbac.roles.${id}.name`), system: true, description: t(`rbac.roles.${id}.description`), perms: { ...ORG_ROLES[id] } }
export const systemRoles = () => ['owner', 'admin', 'editor', 'viewer'].map(systemRole)

/** Whether the role level is enough for the action: can(role, 'alerts', 'write') */
export const can = (role, resource, need = 'read') => RANK[role?.perms?.[resource] ?? 'none'] >= RANK[need]
