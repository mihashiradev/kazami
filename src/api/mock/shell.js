import { computed } from 'vue'
import { Server, Container, Bell, Waypoints } from 'lucide-vue-next'
import { HOSTS, CONTAINERS, ALERTS, PROJECTS, SOURCES as BASE_SOURCES } from '@/data/mock'
import { EXTRA_SOURCES } from '@/data/sourcesMock'
import { useAlerting } from '@/composables/useAlerting'
import { useSources } from '@/composables/useSources'
import { DASH_ICONS, colorValue, useDashboards } from '@/composables/useDashboards'
import { hostStatus, projectById, hostsOfProject } from '@/lib/fleet'
import { t } from '@/i18n'

export function useShell() {
  const dash = useDashboards()
  const alerting = useAlerting()
  const sources = useSources()
  return {
    // "Alerts" counts those firing and not yet acknowledged, "Sources" those not assigned to projects
    counts: computed(() => ({
      '/alerts': alerting.active.value.filter((a) => a.status === 'firing').length,
      '/sources': sources.counts.value.unknown,
    })),
    projects: PROJECTS,
    // Favorite dashboards come from the builder; order: recently changed first
    favorites: computed(() =>
      dash.list
        .filter((d) => d.favorite)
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
    to: `/sources/${src.id}`,
    icon: Waypoints,
    status: src.project ? 'ok' : 'warn',
    keywords: [src.protocol, ...src.tags, src.project ? '' : t('search.unknownKw')].join(' '),
  }))

  return [...hosts, ...containers, ...alerts, ...projects, ...sources]
}
const INDEX = buildIndex()

// Dashboards change on the fly: read them on every search
function dashboardItems() {
  return useDashboards().list.map((d) => ({
    id: `dash:${d.id}`,
    group: 'dashboards',
    title: d.title,
    subtitle: [d.favorite ? t('search.favorite') : '', ...d.tags.map((tag) => `#${tag}`)].filter(Boolean).join(' · ') || t('nav.page.dashboard'),
    to: `/dashboards/${d.id}`,
    icon: DASH_ICONS[d.icon],
    keywords: `${t('search.dashboardKw')} ${d.description} ${d.tags.join(' ')}`,
  }))
}

/** What is searched besides pages */
export const searchItems = () => [...INDEX, ...dashboardItems()]
/** What to show before a query is typed: hosts that need attention */
export const searchHints = () => INDEX.filter((it) => it.group === 'hosts' && it.status !== 'ok')
