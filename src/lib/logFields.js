// Levels and types of log sources: shared by screens, demo and hub
import { t } from '@/i18n'

export const LEVELS = ['error', 'warn', 'info', 'debug']
export const LEVEL_LABEL = {
  error: t('logs.level.error'),
  warn: t('logs.level.warn'),
  info: t('logs.level.info'),
  debug: t('logs.level.debug'),
}
export const TYPES = [
  { key: 'container', label: t('logs.type.container') },
  { key: 'system', label: t('logs.type.system') },
  { key: 'file', label: t('logs.type.file') },
  { key: 'service', label: t('logs.type.service') },
  { key: 'cluster', label: t('logs.type.cluster') },
]
export const BUCKETS = 60 // histogram bars
export const JOURNAL = 'journald' // the source name of the host journal
export const nameLabel = (name) => (name === JOURNAL ? t('logs.page.journald') : name)

/** The part of the window inside the period; null if they do not overlap */
export function clipWindow({ from, to }, start, end) {
  const a = Math.max(from, start)
  const b = Math.min(to, end)
  return from && b > a ? { from: a, to: b } : null
}
