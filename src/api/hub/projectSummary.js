import { computed } from 'vue'
import { alertList } from './alertList'
import { Controls } from './controls'
import { useFleet, useFleetContainers } from './fleet'
import { useSources } from './sources'
import AddHostWizard from '@/components/hosts/AddHostWizard.vue'
import { isProblem } from '@/lib/containerRows'

const STATES = ['off', 'warn', 'ok']

const EMPTY = { hosts: 0, online: 0, offline: 0, problemHosts: 0, containers: 0, running: 0, problemContainers: 0, alerts: 0, firing: 0, critical: 0, pending: 0, acked: 0, silenced: 0, sources: 0, staleSources: 0 }

/** Project summary: () => (id) => summary | null */
export function useProjectSummary() {
  const hosts = useFleet()
  const boxes = useFleetContainers()
  const src = useSources()
  const all = computed(() => {
    const out = {}
    const of = (id) => (out[id] ??= { ...EMPTY, strip: [] })
    for (const r of hosts.rows.value) {
      const s = of(r.project.id)
      s.hosts++
      s[r.host.online ? 'online' : 'offline']++
      if (r.problem) s.problemHosts++
      s.strip.push({ id: r.id, state: !r.host.online ? 'off' : r.problem ? 'warn' : 'ok' })
    }
    for (const c of boxes.rows.value) {
      const s = of(c.project.id)
      if (!c.removed) s.containers++
      if (c.status === 'running') s.running++
      if (isProblem(c)) s.problemContainers++
    }
    for (const s of src.sources.value) {
      if (!s.project) continue
      const one = of(s.project)
      one.sources++
      if (['stale', 'error', 'revoked'].includes(s.status)) one.staleSources++
    }
    for (const a of alertList.items.value) {
      const s = of(a.project)
      s.alerts++
      s[a.status]++
      if (a.status === 'firing' && a.severity === 'critical') s.critical++
    }
    for (const s of Object.values(out)) s.strip.sort((a, b) => STATES.indexOf(a.state) - STATES.indexOf(b.state))
    return out
  })
  return (id) => {
    if (!hosts.ready.value) return null
    const s = all.value[id] ?? { ...EMPTY, strip: [] }
    return { ...s, level: s.offline || s.critical ? 'crit' : s.firing || s.problemHosts || s.problemContainers || s.staleSources ? 'warn' : 'ok' }
  }
}

/** Parts of the project header */
export const projectTools = { telemetry: Controls, addHost: AddHostWizard }
