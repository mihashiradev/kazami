import { computed } from 'vue'
import { Controls } from './controls'
import { useFleet, useFleetContainers } from './fleet'
import AddHostWizard from '@/components/hosts/AddHostWizard.vue'
import { isProblem } from '@/lib/containerRows'

const STATES = ['off', 'warn', 'ok']

/** Project summary: () => (id) => summary | null. It has no alerts or sources yet */
export function useProjectSummary() {
  const hosts = useFleet()
  const boxes = useFleetContainers()
  const all = computed(() => {
    const out = {}
    const of = (id) => (out[id] ??= { hosts: 0, online: 0, offline: 0, problemHosts: 0, containers: 0, running: 0, problemContainers: 0, strip: [] })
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
    for (const s of Object.values(out)) s.strip.sort((a, b) => STATES.indexOf(a.state) - STATES.indexOf(b.state))
    return out
  })
  return (id) => {
    if (!hosts.ready.value) return null
    const s = all.value[id] ?? { hosts: 0, online: 0, offline: 0, problemHosts: 0, containers: 0, running: 0, problemContainers: 0, strip: [] }
    return { ...s, level: s.offline ? 'crit' : s.problemHosts || s.problemContainers ? 'warn' : 'ok' }
  }
}

/** Parts of the project header */
export const projectTools = { telemetry: Controls, addHost: AddHostWizard }
