// What the project settings let you choose from
import { t } from '@/i18n'

export const ROLES = ['owner', 'admin', 'editor', 'viewer'].map((value) => ({
  value,
  label: t(`projects.roles.${value}`),
  hint: t(`projects.roles.${value}Hint`),
}))
export const roleLabel = (r) => ROLES.find((x) => x.value === r)?.label ?? r

export const TINTS = ['green', 'blue', 'orange', 'ink'].map((value) => ({ value, label: t(`projects.tints.${value}`) }))

export const RETENTION = [7, 14, 30, 90, 180]
