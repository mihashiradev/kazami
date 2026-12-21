import { computed, ref } from 'vue'
import AddHostWizard from '@/components/hosts/AddHostWizard.vue'
import TelemetryControls from '@/components/widgets/TelemetryControls.vue'
import { confirmRequired } from './settings'
import { useAlerting } from '@/composables/useAlerting'
import { useProjects as useDemoProjects } from '@/composables/useProjects'
import { useSettings } from '@/composables/useSettings'
import { useSources } from '@/composables/useSources'
import { hostsOf, projectLevel, projectSummary } from '@/lib/projects'
import { isProblemHost } from '@/lib/hostRows'

const STATES = ['off', 'warn', 'ok']

// The same projects as in hub/projects.js, on the useProjects demo data
export function useProjects() {
  const pr = useDemoProjects()
  const sources = useSources()
  return {
    projects: pr.projects,
    ready: ref(true),
    load: async () => {},
    byId: pr.byId,
    canCreate: computed(() => true),
    canEdit: () => true,
    owns: () => true,
    create: async (input) => pr.create(input),
    async update(p, patch, confirm = false) {
      const org = useSettings().state.data.retention.metrics
      if ('retentionDays' in patch && !confirm && (patch.retentionDays ?? org) < (p.retentionDays ?? org)) throw confirmRequired()
      return pr.update(p.id, patch)
    },
    canRemove: (p) => pr.canRemove(p.id),
    async remove(p) {
      // Sources and keys of a project are not deleted: they become unknown and wait to be assigned again
      for (const s of sources.sources.value) if (s.project === p.id) sources.update(s.id, { project: null })
      for (const tk of sources.state.tokens) if (tk.project === p.id) tk.project = null
      pr.remove(p.id)
    },
    invite: async (p, input) => (pr.invite(p.id, input), null),
    setRole: async (p, m, role) => pr.setRole(p.id, m.email, role),
    removeMember: async (p, m) => pr.removeMember(p.id, m.email),
    isLastOwner: (p, m) => pr.isLastOwner(p.id, m.email),
  }
}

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

export function useProjectUsage(id) {
  const al = useAlerting()
  const src = useSources()
  const st = useSettings()
  const pr = useDemoProjects()
  return computed(() => {
    const p = id()
    const agents = hostsOf(p).reduce((n, h) => n + 420 + h.containers.total * 36, 0)
    const external = src.sources.value.filter((s) => s.project === p).reduce((n, s) => n + (s.series ?? 0), 0)
    return {
      series: agents + external,
      days: pr.byId(p)?.retentionDays ?? st.state.data.retention.metrics,
      keysTo: `/projects/${p}/sources`,
      downsample: true,
      keys: src.state.tokens.filter((tk) => tk.project === p && !tk.revoked).length,
      routes: al.state.routes.filter((r) => r.matchers.some((m) => m.label === 'project' && m.value === p)).length,
    }
  })
}

export const projectTools = { telemetry: TelemetryControls, addHost: AddHostWizard }
