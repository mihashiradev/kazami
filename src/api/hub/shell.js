// @ts-check
import { computed, ref, shallowRef, watch } from 'vue'
import { Bell, Boxes, Container, HeartPulse, Layers, Server, UserRound, Waypoints } from 'lucide-vue-next'
import { api } from '../client'
import { alertList, firing } from './alertList'
import { builtIn } from './alerting'
import { useAuth } from './auth'
import { dashboardList } from './dashboards'
import { useProjects } from './projects'
import { useSources } from './sources'
import { DASH_ICONS, colorValue } from '@/lib/dashboards/look'
import { useProjectScope } from '@/composables/useProjectScope'
import { t } from '@/i18n'

const auth = useAuth()
const { projects } = useProjects()

// Side menu and search
export function useShell() {
  alertList.use()
  dashboardList.use()
  const src = useSources()
  const { inScope } = useProjectScope()
  return {
    counts: computed(() => ({ '/alerts': firing.value.filter((a) => inScope(a.labels.project)).length, '/settings/sources': src.counts.value.unknown })),
    // Favorite dashboards of the selected project and shared ones; recently changed first
    favorites: computed(() =>
      dashboardList.items.value
        .filter((d) => d.favorite && (!d.project || inScope(d.project)))
        .sort((a, b) => b.updatedAt - a.updatedAt)
        .map((d) => ({ to: `/dashboards/${d.id}`, label: d.title, icon: DASH_ICONS[d.icon], iconColor: colorValue(d.color) })),
    ),
  }
}

// ——— Search ———
const KINDS = {
  dashboard: (i) => ({ group: 'dashboards', icon: DASH_ICONS[i.icon], to: `/dashboards/${i.id}`, subtitle: i.detail || t('nav.page.dashboard'), status: undefined }),
  host: (i) => ({ group: 'hosts', icon: Server, to: `/hosts/${encodeURIComponent(i.id)}`, subtitle: withProject(i, i.detail) }),
  cluster: (i) => ({ group: 'clusters', icon: Boxes, to: `/clusters/${i.id}`, subtitle: withProject(i, i.detail) }),
  service: (i) => ({ group: 'services', icon: Layers, to: `/services/${i.id}`, subtitle: withProject(i, i.host || i.detail) }),
  container: (i) => ({ group: 'containers', icon: Container, to: `/hosts/${encodeURIComponent(i.host)}/containers/${encodeURIComponent(i.id)}`, subtitle: `${i.host} · ${i.detail}` }),
  check: (i) => ({ group: 'checks', icon: HeartPulse, to: `/checks/${i.id}`, subtitle: withProject(i, i.detail) }),
  alert: (i) => ({ group: 'alerts', icon: Bell, to: { path: '/alerts', query: { alert: i.id } }, title: builtIn(i.detail, 'name') ?? i.title, subtitle: withProject(i, i.host) }),
  project: (i) => ({ group: 'projects', badge: { letter: projects.value.find((p) => p.id === i.id)?.letter ?? i.title[0], tint: i.color }, to: `/projects/${i.id}`, subtitle: i.detail }),
  source: (i) => ({ group: 'sources', icon: Waypoints, to: `/settings/sources/${i.id}`, subtitle: i.project ? withProject(i, i.detail) : t('search.sourceUnassigned', { addr: i.detail }) }),
  user: (i) => ({ group: 'users', icon: UserRound, to: '/settings/users', title: i.title || i.detail, subtitle: i.detail }),
}
const withProject = (i, text) => [projects.value.find((p) => p.id === i.project)?.name, text].filter(Boolean).join(' · ')
const TYPING_MS = 150

/** The hub searches: it sees everything the person may see, even lists not opened yet. An empty query means what needs attention */
export function useSearchItems(query, open) {
  const items = shallowRef(/** @type {any[]} */ ([]))
  const busy = ref(false)
  const failed = ref('')
  /** @type {AbortController | null} */
  let abort = null
  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let timer
  async function find() {
    const slug = auth.org.value?.slug
    if (!slug) return (busy.value = false)
    const mine = (abort = new AbortController())
    try {
      const { items: found } = await api('get', '/orgs/{org}/search', { params: { org: slug }, query: { q: query.value.trim() }, signal: mine.signal })
      if (mine.signal.aborted) return
      items.value = found.map((i) => ({ id: `${i.kind}:${i.host}/${i.id}`, title: i.title, status: i.state || undefined, ...KINDS[i.kind](i) }))
      failed.value = ''
    } catch (e) {
      if (mine.signal.aborted) return
      items.value = []
      failed.value = e.text ?? String(e)
    }
    busy.value = false
  }
  watch([query, open], ([q], [was]) => {
    abort?.abort()
    clearTimeout(timer)
    if (!open.value) return void (items.value = [])
    busy.value = true
    timer = setTimeout(find, q === was || !q ? 0 : TYPING_MS)
  })
  return { items, busy, failed }
}
