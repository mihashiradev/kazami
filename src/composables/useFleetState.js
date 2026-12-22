import { computed } from 'vue'
import { useAlerting } from '@backend/alerting'
import { useFleet, useFleetContainers } from '@backend/fleet'
import { useProjects } from '@backend/projects'
import { STATES, isProblem } from '@/lib/containerRows'
import { t } from '@/i18n'

// The state of the whole fleet for "Overview": hosts, containers, alerts and projects as one set.
// Computed from the same lists their pages show, so the numbers are the same everywhere.
const RANK = { critical: 0, warning: 1, info: 2 }
const minutesAgo = (ms) => Math.max(0, Math.floor((Date.now() - ms) / 60_000))
const hostLink = (host) => `/hosts/${encodeURIComponent(host)}`

export const metricOf = (row, key) => (row.host.online ? (row[key] ?? null) : null)

/** ok | warn | crit | off */
export const hostStatus = (row) => (!row?.host.online ? 'off' : row.alerts ? 'crit' : row.ctrDown ? 'warn' : 'ok')

export function useFleetState() {
  const fleet = useFleet()
  const boxes = useFleetContainers()
  const al = useAlerting()
  const { projects } = useProjects()

  const rows = fleet.rows
  const online = computed(() => rows.value.filter((r) => r.host.online))
  const byId = computed(() => new Map(rows.value.map((r) => [r.id, r])))

  // Firing before pending, critical before warnings, newer ones higher.
  // What was acknowledged or silenced no longer needs attention.
  const alerts = computed(() =>
    al.active.value
      .filter((a) => a.status === 'firing' || a.status === 'pending')
      .map((a) => ({
        id: a.key,
        name: a.rule.name,
        severity: a.rule.severity,
        state: a.status,
        host: a.labels.host ?? '',
        where: a.labels.container || a.labels.service || a.labels.host || '',
        project: a.project ?? al.projectOf(a.labels),
        value: a.valueText,
        sinceMin: minutesAgo(a.since),
        to: { path: '/alerts', query: { alert: a.key } },
      }))
      .sort((a, b) => (a.state === 'firing' ? 0 : 1) - (b.state === 'firing' ? 0 : 1) || (RANK[a.severity] ?? 3) - (RANK[b.severity] ?? 3) || a.sinceMin - b.sinceMin),
  )

  const live = computed(() => boxes.rows.value.filter((c) => !c.removed))
  const containers = computed(() => ({ running: live.value.filter((c) => c.status === 'running').length, total: live.value.length }))
  const containerStates = computed(() => STATES.map((s) => ({ ...s, n: boxes.rows.value.filter((c) => c.stateKey === s.key).length })).filter((s) => s.n))
  // Crashed and restarting ones matter more than a failed check; a silent host is one row for all its containers
  const containerIssues = computed(() =>
    [
      ...boxes.rows.value.filter(isProblem).map((c) => ({
        id: c.id, kind: c.stateKey, rank: c.stateKey === 'unhealthy' ? 1 : 0, name: c.name, host: c.host, project: c.project.id,
        badge: c.state.label, reason: c.reason, sinceMin: c.sinceMin, to: `${hostLink(c.host)}/containers/${encodeURIComponent(c.name)}`,
      })),
      ...rows.value.filter((r) => !r.host.online && r.host.containers.total).map((r) => ({
        id: `silent:${r.id}`, kind: 'silent', rank: 2, name: '', host: r.id, project: r.project.id, count: r.host.containers.total,
        badge: t('fleet.silent'), reason: t('fleet.silentReason'), sinceMin: r.host.silentMin, to: hostLink(r.id),
      })),
    ].sort((a, b) => a.rank - b.rank || a.sinceMin - b.sinceMin),
  )

  return {
    /** The lists have arrived: before that we must not say "all is well" */
    ready: computed(() => fleet.ready.value && boxes.ready.value && al.ready.value),
    failed: computed(() => fleet.failed.value || boxes.failed.value || al.failed.value),
    canAdd: fleet.canAdd,
    projects,
    projectById: (id) => projects.value.find((p) => p.id === id) ?? null,
    rows,
    online,
    hostById: (id) => byId.value.get(id) ?? null,
    hostsOf: (project) => rows.value.filter((r) => r.project.id === project),
    alerts,
    firing: computed(() => alerts.value.filter((a) => a.state === 'firing')),
    pending: computed(() => alerts.value.filter((a) => a.state === 'pending')),
    containers,
    containerStates,
    containerIssues,
  }
}
