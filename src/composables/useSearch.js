import { computed, unref } from 'vue'
import { Server, Container, Bell, Waypoints } from 'lucide-vue-next'
import { HOSTS, CONTAINERS, ALERTS, PROJECTS, SOURCES as BASE_SOURCES } from '@/data/mock'
import { EXTRA_SOURCES } from '@/data/sourcesMock'

const SOURCES = [...BASE_SOURCES, ...EXTRA_SOURCES]
import { MAIN_NAV, EXTRA_PAGES } from '@/config/navigation'
import { DASH_ICONS, useDashboards } from '@/composables/useDashboards'
import { hostStatus, projectById, hostsOfProject } from '@/lib/fleet'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Group keys; labels are search.group.<key>
const GROUPS = ['pages', 'dashboards', 'hosts', 'containers', 'alerts', 'projects', 'sources']
const PER_GROUP = 6

function buildIndex() {
  const pages = [...MAIN_NAV, ...EXTRA_PAGES].map((p) => ({
    id: `page:${p.to}`,
    group: 'pages',
    title: p.label,
    subtitle: t('search.page'),
    to: p.to,
    icon: p.icon,
    keywords: p.keywords ?? '',
  }))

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

  return [...pages, ...hosts, ...containers, ...alerts, ...projects, ...sources].map((item) => ({
    ...item,
    haystack: normalize(`${item.title} ${item.subtitle} ${item.keywords ?? ''}`),
    needle: normalize(item.title),
  }))
}

const INDEX = buildIndex()

// Dashboards change on the fly, so they are added to the index on every search
function dashboardItems() {
  return useDashboards().list.map((d) => {
    const item = {
      id: `dash:${d.id}`,
      group: 'dashboards',
      title: d.title,
      subtitle: [d.favorite ? t('search.favorite') : '', ...d.tags.map((tag) => `#${tag}`)].filter(Boolean).join(' · ') || t('nav.page.dashboard'),
      to: `/dashboards/${d.id}`,
      icon: DASH_ICONS[d.icon],
      keywords: `${t('search.dashboardKw')} ${d.description} ${d.tags.join(' ')}`,
    }
    return { ...item, haystack: normalize(`${item.title} ${item.subtitle} ${item.keywords}`), needle: normalize(item.title) }
  })
}

function group(items, labels = {}) {
  let i = 0
  return GROUPS.map((g) => ({ label: labels[g] ?? t(`search.group.${g}`), items: items.filter((it) => it.group === g) }))
    .filter((g) => g.items.length)
    .map((g) => ({ ...g, items: g.items.map((it) => ({ ...it, index: i++ })) }))
}

/** Search over sections, hosts, containers, alerts, projects and sources. */
export function useSearch(query) {
  const results = computed(() => {
    const q = normalize(unref(query).trim())
    const index = [...INDEX, ...dashboardItems()]
    if (!q) {
      const quick = index.filter((it) => it.group === 'pages').slice(0, 6)
      const attention = index.filter((it) => it.group === 'hosts' && it.status !== 'ok')
      return group([...quick, ...attention], { hosts: t('search.attention') })
    }
    const tokens = q.split(/\s+/)
    const found = index.filter((it) => tokens.every((tok) => it.haystack.includes(tok)))
      .map((it) => ({ ...it, score: it.needle.startsWith(q) ? 0 : it.needle.includes(q) ? 1 : 2 }))
      .sort((a, b) => a.score - b.score)
    const limited = GROUPS.flatMap((g) => found.filter((it) => it.group === g).slice(0, PER_GROUP))
    return group(limited)
  })

  const flat = computed(() => results.value.flatMap((g) => g.items))
  return { results, flat }
}

/** Splits text into parts to highlight a match. */
export function highlight(text, query) {
  const q = normalize(query.trim()).split(/\s+/)[0]
  if (!q) return [{ text, hit: false }]
  const at = normalize(text).indexOf(q)
  if (at < 0) return [{ text, hit: false }]
  return [
    { text: text.slice(0, at), hit: false },
    { text: text.slice(at, at + q.length), hit: true },
    { text: text.slice(at + q.length), hit: false },
  ].filter((p) => p.text)
}
