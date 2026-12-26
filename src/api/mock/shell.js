import { computed, ref } from 'vue'
import { Boxes, Server, Container, Bell, Waypoints } from 'lucide-vue-next'
import { HOSTS, CONTAINERS, ALERTS, PROJECTS, SOURCES as BASE_SOURCES } from '@/data/mock'
import { EXTRA_SOURCES } from '@/data/sourcesMock'
import { useAlerting } from '@backend/alerting'
import { useSources } from './sources'
import { useDashboards } from './dashboards'
import { useServices } from './services'
import { checksOn, useChecks } from './checks'
import { useClusters } from './clusters'
import { KINDS } from '@/lib/checks'
import { iconOf, typeLabel } from '@/lib/services'
import { DASH_ICONS, colorValue } from '@/lib/dashboards/look'
import { useProjectScope } from '@/composables/useProjectScope'
import { hostStatus, projectById, hostsOfProject } from '@/data/fleetMock'
import { matching } from '@/lib/search'
import { t } from '@/i18n'

export function useShell() {
  const { list } = useDashboards()
  const alerting = useAlerting()
  const { inScope } = useProjectScope()
  const sources = useSources()
  return {
    // "Alerts" counts those firing and not yet acknowledged, "Sources" those not assigned to projects
    counts: computed(() => ({
      '/alerts': alerting.active.value.filter((a) => a.status === 'firing' && inScope(alerting.projectOf(a.labels))).length,
      '/settings/sources': sources.counts.value.unknown,
    })),
    // Favorite dashboards of the selected project and shared ones; recently changed first
    favorites: computed(() =>
      list.value
        .filter((d) => d.favorite && (!d.project || inScope(d.project)))
        .sort((a, b) => b.updatedAt - a.updatedAt)
        .map((d) => ({ to: `/dashboards/${d.id}`, label: d.title, icon: DASH_ICONS[d.icon], iconColor: colorValue(d.color) })),
    ),
  }
}

// ——— Search ———
const SOURCES = [...BASE_SOURCES, ...EXTRA_SOURCES]

function buildIndex() {
  const hosts = HOSTS.map((h) => ({
    id: `host:${h.id}`,
    group: 'hosts',
    title: h.id,
    subtitle: `${projectById(h.project).name} · ${h.os} · ${h.arch}`,
    to: `/hosts/${h.id}`,
    icon: Server,
    status: hostStatus(h),
  }))

  const containers = CONTAINERS.map((c) => ({
    id: `ctr:${c.id}`,
    group: 'containers',
    title: c.name,
    subtitle: `${c.host} · ${c.compose} · ${c.image}`,
    to: `/hosts/${c.host}/containers/${c.name}`,
    icon: Container,
    status: c.status !== 'running' ? 'crit' : c.health === 'unhealthy' ? 'warn' : 'ok',
  }))

  const alerts = ALERTS.map((a) => ({
    id: `alert:${a.id}`,
    group: 'alerts',
    title: a.name,
    subtitle: `${a.host} · ${a.state}`,
    to: '/alerts',
    icon: Bell,
    status: a.state === 'pending' ? 'warn' : a.severity === 'critical' ? 'crit' : 'warn',
  }))

  const projects = PROJECTS.map((p) => {
    const n = hostsOfProject(p.id).length
    return {
      id: `project:${p.id}`,
      group: 'projects',
      title: p.name,
      subtitle: t('search.hosts', n),
      to: `/projects/${p.id}`,
      badge: { letter: p.letter, tint: p.tint },
    }
  })

  const sources = SOURCES.map((src) => ({
    id: `source:${src.id}`,
    group: 'sources',
    title: src.name,
    subtitle: src.project
      ? `${projectById(src.project).name} · ${src.addr}`
      : t('search.sourceUnassigned', { addr: src.addr }),
    to: `/settings/sources/${src.id}`,
    icon: Waypoints,
    status: src.project ? 'ok' : 'warn',
    keywords: [src.protocol, ...src.tags, src.project ? '' : t('search.unknownKw')].join(' '),
  }))

  return [...hosts, ...containers, ...alerts, ...projects, ...sources]
}
const INDEX = buildIndex()

// Dashboards change on the fly: read them on every search
function dashboardItems() {
  return useDashboards().list.value.map((d) => ({
    id: `dash:${d.id}`,
    group: 'dashboards',
    title: d.title,
    subtitle: [d.favorite ? t('search.favorite') : '', ...d.tags.map((tag) => `#${tag}`)].filter(Boolean).join(' · ') || t('nav.page.dashboard'),
    to: `/dashboards/${d.id}`,
    icon: DASH_ICONS[d.icon],
    keywords: `${t('search.dashboardKw')} ${d.description} ${d.tags.join(' ')}`,
  }))
}

// Services by their current state
const serviceItems = () =>
  useServices().rows.value.map((s) => ({
    id: `service:${s.id}`,
    group: 'services',
    title: s.name,
    subtitle: [s.project.name, typeLabel(s), s.hosts.join(', ')].filter(Boolean).join(' · '),
    to: `/services/${s.id}`,
    icon: iconOf(s),
    status: s.dot,
    keywords: s.stack,
  }))

const clusterItems = () => useClusters().rows.value.map((c) => ({ id: `cluster:${c.id}`, group: 'clusters', title: c.name, subtitle: c.phrase, to: `/clusters/${c.id}`, icon: Boxes, status: c.dot }))

const checkItems = () =>
  (checksOn.value ? useChecks().rows.value : []).map((c) => ({
    id: `check:${c.id}`, group: 'checks', title: c.name, subtitle: `${c.project.name} · ${c.target}`, to: `/checks/${c.id}`, icon: KINDS[c.kind].icon, status: c.dot, keywords: c.host,
  }))

/** Before a query is typed: hosts that need attention */
export function useSearchItems(query) {
  return {
    items: computed(() => (query.value.trim() ? matching([...dashboardItems(), ...serviceItems(), ...checkItems(), ...clusterItems(), ...INDEX], query.value) : INDEX.filter((it) => it.group === 'hosts' && it.status !== 'ok'))),
    busy: ref(false),
    failed: ref(''),
  }
}
