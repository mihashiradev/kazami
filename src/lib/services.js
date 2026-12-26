// Services: one program and all its containers. Types, groups and row order
import { AppWindow, Database, Globe, Wrench, Zap } from 'lucide-vue-next'
import { num } from '@/lib/format'
import { rate } from '@/lib/sources'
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

const BY_IMAGE = [
  ['postgres', /(^|\/)(postgres|postgresql|postgis|timescaledb)$/],
  ['mysql', /(^|\/)(mysql|mariadb|percona)$/],
  ['redis', /(^|\/)(redis|valkey)$/],
  ['nginx', /(^|\/)(nginx|openresty)$/],
]
const KIND_OF_TYPE = { postgres: 'data', mysql: 'data', redis: 'data', nginx: 'web' }
// Programs without ready charts: the image only tells which group they belong to
const KIND_OF_IMAGE = [
  ['data', /(^|\/)(mongo|mongodb|clickhouse(-server)?|elasticsearch|opensearch|memcached|rabbitmq|kafka|cassandra|influxdb|minio|etcd)$/],
  ['web', /(^|\/)(traefik|caddy|haproxy|envoy|httpd|kong)$/],
  ['aux', /(^|\/)(grafana|prometheus|alertmanager|loki|promtail|cadvisor|watchtower|portainer(-ce)?|autoheal|kazami(-hub|-agent)?)$|[-_]exporter$/],
]
const KIND_OF_STACK = { db: 'data', cache: 'data', edge: 'web', monitoring: 'aux', logging: 'aux', ops: 'aux', security: 'aux', mesh: 'aux' }

/** What program it is: the type from the image, the purpose from the type, image or stack name */
export function classify(name, stack, repo) {
  if (name === 'redis-sentinel') return { type: null, kind: 'aux' }
  const type = BY_IMAGE.find(([, re]) => re.test(repo))?.[0] ?? null
  return { type, kind: KIND_OF_TYPE[type] ?? KIND_OF_IMAGE.find(([, re]) => re.test(repo))?.[0] ?? KIND_OF_STACK[stack] ?? 'app' }
}

const levelOf = (warn, crit) => (v) => (v == null ? 'ok' : v >= crit ? 'crit' : v >= warn ? 'warn' : 'ok')
/** From what error share (%) and what response time (ms) a number is highlighted */
export const REQUEST_LEVELS = { err: levelOf(2, 5), p95: levelOf(800, 2000) }

/** Main numbers of a program that answers requests: rps per second, err in %, p95 in ms */
export const requestNumbers = ({ rps, err, p95 }) => [
  { key: 'rps', label: t('services.m.requests'), value: rate(rps), unit: t('services.unit.perSec'), sub: t('services.m.nowSub') },
  { key: 'err', label: t('services.m.errors'), value: num(err, 1), unit: '%', sub: t('services.m.errorsSub'), level: REQUEST_LEVELS.err(err) },
  { key: 'p95', label: t('services.m.latency'), value: num(p95), unit: t('services.unit.ms'), sub: t('services.m.p95Sub'), level: REQUEST_LEVELS.p95(p95) },
]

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

/** Who else is in the same stack. Identical stacks on different hosts are different, unless it is Swarm */
export function neighboursOf(rows, s) {
  if (!s.stack) return []
  const near = (x) => s.swarm || !s.hosts.length || !x.hosts.length || x.hosts.some((h) => s.hosts.includes(h))
  return sortServices(rows.filter((x) => x.id !== s.id && x.stack === s.stack && x.project.id === s.project.id && near(x))).slice(0, 6)
}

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
