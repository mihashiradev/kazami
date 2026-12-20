// Host rows for the dense modes (table, map): current values,
// threshold levels, sorting and grouping.
import { ALERTS, HUB, PROJECTS } from '@/data/mock'
import { projectById } from '@/lib/fleet'
import { mean } from '@/lib/format'

const firingByHost = ALERTS.filter((a) => a.state === 'firing').reduce((acc, a) => {
  acc[a.host] = (acc[a.host] ?? 0) + 1
  return acc
}, {})

export const alertsOf = (hostId) => firingByHost[hostId] ?? 0

export const isProblemHost = (h) => !h.online || alertsOf(h.id) > 0 || h.containers.running < h.containers.total

/** Threshold level of a metric: '' | 'is-warn' | 'is-crit'. For load it depends on the number of cores. */
export function level(key, value, host) {
  if (value == null) return ''
  if (key === 'load') return value >= host.cores ? 'is-crit' : value >= host.cores * 0.75 ? 'is-warn' : ''
  const [warn, crit] = key === 'cpu' ? [75, 90] : [80, 90]
  return value >= crit ? 'is-crit' : value >= warn ? 'is-warn' : ''
}

export function hostRow(h, t) {
  const v = (key) => (h.online ? t.hostValue(h.id, key) : null)
  return {
    host: h,
    id: h.id,
    project: projectById(h.project),
    cpu: v('cpu'),
    mem: v('mem'),
    disk: v('disk'),
    load: v('load'),
    net: v('net'),
    alerts: alertsOf(h.id),
    problem: isProblemHost(h),
    ctrDown: h.containers.total - h.containers.running,
    agentOld: h.agent !== HUB.version,
  }
}

// The higher, the more urgent: for the "problems first" sorting
const urgency = (r) => (!r.host.online ? 3 : r.alerts ? 2 : r.ctrDown ? 1 : 0)

const SORTERS = {
  attention: (a, b) => urgency(b) - urgency(a) || a.id.localeCompare(b.id, 'en', { numeric: true }),
  name: (a, b) => a.id.localeCompare(b.id, 'en', { numeric: true }),
  containers: (a, b) => a.ctrDown - b.ctrDown || a.host.containers.total - b.host.containers.total,
  alerts: (a, b) => a.alerts - b.alerts,
  uptime: (a, b) => (a.host.uptimeDays ?? 0) - (b.host.uptimeDays ?? 0),
}

/** sort: { key, dir }, dir: 'asc' | 'desc'. Empty values (a host out of contact) are always at the bottom. */
export function sortRows(rows, sort) {
  const sign = sort.dir === 'asc' ? 1 : -1
  const byKey = SORTERS[sort.key]
  return [...rows].sort((a, b) => {
    if (sort.key === 'attention') return byKey(a, b)
    if (byKey) return sign * byKey(a, b) || SORTERS.name(a, b)
    const x = a[sort.key]
    const y = b[sort.key]
    if (x == null && y == null) return SORTERS.name(a, b)
    if (x == null) return 1
    if (y == null) return -1
    return sign * (x - y) || SORTERS.name(a, b)
  })
}

/** Groups for the table and the map. by: 'none' | 'project' */
export function groupRows(rows, by) {
  if (by !== 'project') return [{ key: 'all', label: null, rows }]
  return PROJECTS.map((p) => ({
    key: p.id,
    label: p.name,
    project: p,
    rows: rows.filter((r) => r.host.project === p.id),
  })).filter((g) => g.rows.length)
}

/** Group summary: metric averages, containers, problems */
export function groupSummary(rows) {
  const avg = (key) => mean(rows.map((r) => r[key]))
  return {
    count: rows.length,
    problems: rows.filter((r) => r.problem).length,
    offline: rows.filter((r) => !r.host.online).length,
    cpu: avg('cpu'),
    mem: avg('mem'),
    disk: avg('disk'),
    running: rows.reduce((n, r) => n + r.host.containers.running, 0),
    total: rows.reduce((n, r) => n + r.host.containers.total, 0),
    alerts: rows.reduce((n, r) => n + r.alerts, 0),
  }
}
