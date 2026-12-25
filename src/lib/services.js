// Services: one program and all its containers. Types, groups and row order
import { AppWindow, Database, Globe, Wrench, Zap } from 'lucide-vue-next'
import { t } from '@/i18n'

/** Programs that have ready charts and rules */
export const TYPES = {
  postgres: { label: 'PostgreSQL', icon: Database, port: 5432 },
  mysql: { label: 'MySQL', icon: Database, port: 3306 },
  redis: { label: 'Redis', icon: Zap, port: 6379 },
  nginx: { label: 'nginx', icon: Globe, port: 80 },
}

/** What a service is for: list groups in display order. Internal ones are collapsed: they are many and rarely looked at */
export const KINDS = {
  app: { label: t('services.kind.app'), icon: AppWindow },
  data: { label: t('services.kind.data'), icon: Database },
  web: { label: t('services.kind.web'), icon: Globe },
  aux: { label: t('services.kind.aux'), icon: Wrench, folded: true },
}

export const iconOf = (s) => (TYPES[s.type] ?? KINDS[s.kind]).icon
export const typeLabel = (s) => TYPES[s.type]?.label ?? KINDS[s.kind].label

/** ok | down | partial | silent | stopped */
export const SERVICE_STATE = {
  ok: { label: t('services.state.ok'), tone: 'ok', dot: 'ok' },
  partial: { label: t('services.state.partial'), tone: 'warn', dot: 'warn' },
  down: { label: t('services.state.down'), tone: 'crit', dot: 'crit' },
  silent: { label: t('services.state.silent'), tone: 'muted', dot: 'off' },
  stopped: { label: t('services.state.stopped'), tone: 'muted', dot: 'off' },
}
const RANK = { down: 0, partial: 1, ok: 2, silent: 3, stopped: 4 }
/** A single container without charts of its own type: the service adds nothing to the container list */
export const isSingleContainer = (s) => s.origin === 'container' && s.containers.length === 1 && s.metrics !== 'on'
export const isProblem = (s) => s.stateKey === 'down' || s.stateKey === 'partial'

const byName = (a, b) => a.name.localeCompare(b.name, 'en', { numeric: true }) || a.project.name.localeCompare(b.project.name)
/** Failures first, then those with metrics of their own, then by name; internal ones last */
export const sortServices = (rows) => [...rows].sort((a, b) => RANK[a.stateKey] - RANK[b.stateKey] || (a.kind === 'aux') - (b.kind === 'aux') || !!b.main.length - !!a.main.length || byName(a, b))

/** by: kind | project | none */
export function groupServices(rows, by) {
  if (by === 'none') return [{ key: 'all', label: '', rows }]
  const keys = by === 'kind' ? Object.keys(KINDS) : [...new Set(rows.map((s) => s.project.id))]
  return keys
    .map((key) => {
      const list = rows.filter((s) => (by === 'kind' ? s.kind : s.project.id) === key)
      const project = by === 'project' ? list[0]?.project : null
      return { key: `${by}:${key}`, label: project?.name ?? KINDS[key]?.label, project, folded: !!KINDS[key]?.folded, rows: list, problems: list.filter(isProblem).length }
    })
    .filter((g) => g.rows.length)
}
