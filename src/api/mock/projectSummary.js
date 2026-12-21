import { Controls } from './controls'
import AddHostWizard from '@/components/hosts/AddHostWizard.vue'
import { useAlerting } from '@/composables/useAlerting'
import { useSources } from '@/composables/useSources'
import { isProblemHost } from '@/data/hostRowsMock'
import { hostsOf, projectLevel, projectSummary } from '@/lib/projects'

const STATES = ['off', 'warn', 'ok']

/** Project summary: () => (id) => summary */
export function useProjectSummary() {
  const al = useAlerting()
  const src = useSources()
  return (id) => {
    const s = projectSummary(id, { alerts: al.active.value, sources: src.sources.value })
    const strip = hostsOf(id)
      .map((h) => ({ id: h.id, state: !h.online ? 'off' : isProblemHost(h) ? 'warn' : 'ok' }))
      .sort((a, b) => STATES.indexOf(a.state) - STATES.indexOf(b.state))
    return { ...s, level: projectLevel(s), strip }
  }
}

/** Parts of the project header */
export const projectTools = { telemetry: Controls, addHost: AddHostWizard }
