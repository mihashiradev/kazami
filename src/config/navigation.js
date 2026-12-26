// The single source of navigation items: the menu and search are built from it.
import {
  Boxes,
  House,
  HeartPulse,
  PanelTop,
  MessageSquareText,
  Server,
  Container,
  ChartSpline,
  ScrollText,
  LayoutDashboard,
  Bell,
  Megaphone,
  Waypoints,
  Workflow,
  Layers,
  Signpost,
  UserRound,
  Settings,
  BookOpen,
  LayoutGrid,
  Braces,
  Building2,
  Database,
  LockKeyhole,
  LogIn,
  ShieldCheck,
  SlidersHorizontal,
  Users,
} from 'lucide-vue-next'
import { t } from '@/i18n'

// Menu: where it runs (hosts), what runs (services) and what you watch it with.
// also — pages of the same section: the item is highlighted on them too
const CONTAINERS = { to: '/containers', label: t('nav.containers'), icon: Container, keywords: 'docker podman compose' }
const SERVICES = { to: '/services', label: t('nav.services'), icon: Layers, keywords: t('nav.kw.services') }
const STATUS_PAGES = { to: '/status-pages', label: t('nav.statusPages'), icon: PanelTop, keywords: t('nav.kw.statusPages') }
const METRICS = { to: '/metrics', label: t('nav.metrics'), icon: ChartSpline, keywords: t('nav.kw.metrics') }
const NOTIFICATIONS = { to: '/notifications', label: t('nav.notifications'), icon: Megaphone, keywords: t('nav.kw.notifications') }

// workloads — what the organization put in the menu: services or containers. The other list is on the neighbouring tab
// on — which hub features are enabled: { traces, checks, clusters }. Disabled ones are not in the menu or search
export const mainNav = (workloads, on) => [
  { to: '/', label: t('nav.overview'), icon: House, keywords: t('nav.kw.overview'), also: ['/projects'] },
  { to: '/ai', label: 'Kazami AI', icon: MessageSquareText, keywords: t('nav.kw.ai') },
  { to: '/hosts', label: t('nav.hosts'), icon: Server, keywords: t('nav.kw.hosts') },
  ...(on.clusters ? [{ to: '/clusters', label: t('nav.clusters'), icon: Boxes, keywords: t('nav.kw.clusters') }] : []),
  workloads === 'services' ? { ...SERVICES, also: ['/containers'] } : { ...CONTAINERS, also: ['/services'] },
  ...(on.checks ? [{ to: '/checks', label: t('nav.checks'), icon: HeartPulse, keywords: t('nav.kw.checks'), also: ['/status-pages'] }] : []),
  { to: '/dashboards', label: t('nav.dashboards'), icon: LayoutDashboard, keywords: t('nav.kw.dashboards'), also: ['/metrics'] },
  { to: '/logs', label: t('nav.logs'), icon: ScrollText, keywords: t('nav.kw.logs') },
  ...(on.traces ? [{ to: '/traces', label: t('nav.traces'), icon: Workflow, keywords: t('nav.kw.traces') }] : []),
  { to: '/alerts', label: t('nav.alerts'), icon: Bell, keywords: t('nav.kw.alerts'), also: ['/notifications'] },
]

// Pages of one section: switched by tabs in the top bar
export const pageTabs = (workloads, on) => [
  workloads === 'services' ? [SERVICES, { ...CONTAINERS, label: t('nav.allContainers') }] : [CONTAINERS, SERVICES],
  ...(on.checks ? [[{ to: '/checks', label: t('nav.checks') }, STATUS_PAGES]] : []),
  [{ to: '/dashboards', label: t('nav.dashboards') }, METRICS],
  [{ to: '/alerts', label: t('nav.alerts') }, NOTIFICATIONS],
]

export const SETTINGS_NAV = {
  to: '/settings',
  label: t('nav.settings'),
  icon: Settings,
  keywords: t('nav.kw.settings'),
}

// Sections that are not in the menu but are found by search
export const extraPages = (workloads, on) => [
  workloads === 'services' ? CONTAINERS : SERVICES,
  ...(on.checks ? [STATUS_PAGES] : []),
  METRICS,
  NOTIFICATIONS,
  { to: '/projects', label: t('nav.allProjects'), icon: LayoutGrid },
  { to: '/alerts/routing', label: t('nav.alertRoutes'), icon: Signpost, keywords: t('nav.kw.alertRoutes') },
  { to: '/audit', label: t('nav.audit'), icon: ScrollText, keywords: t('nav.kw.audit') },
  { to: '/profile', label: t('nav.profile'), icon: UserRound, keywords: t('nav.kw.profile') },
  { to: '/help', label: t('nav.help'), icon: BookOpen, keywords: t('nav.kw.help') },
]

// Settings sections; without area a section is visible to everyone
export const SETTINGS_SECTIONS = [
  { to: '/settings', key: 'general', page: 'settingsGeneral', area: 'org', label: t('settings.nav.general'), keywords: t('nav.kw.settings'), icon: SlidersHorizontal },
  { to: '/settings/orgs', key: 'orgs', page: 'settingsOrgs', label: t('settings.nav.orgs'), keywords: t('nav.kw.orgs'), icon: Building2 },
  { to: '/settings/users', key: 'users', page: 'settingsUsers', area: 'users', label: t('settings.nav.users'), icon: Users },
  { to: '/settings/roles', key: 'roles', page: 'settingsRoles', area: 'users', label: t('settings.nav.roles'), icon: ShieldCheck },
  { to: '/settings/sso', key: 'sso', page: 'settingsSso', area: 'org', label: t('settings.nav.sso'), icon: LogIn },
  { to: '/settings/ai', key: 'ai', page: 'settingsAi', area: 'org', label: 'Kazami AI', icon: MessageSquareText },
  { to: '/settings/api', key: 'api', page: 'settingsApi', area: 'org', label: t('settings.nav.api'), icon: Braces },
  { to: '/settings/security', key: 'security', page: 'settingsSecurity', area: 'org', label: t('settings.nav.security'), icon: LockKeyhole },
  { to: '/settings/sources', key: 'sources', page: 'sources', area: 'sources', label: t('settings.nav.sources'), keywords: t('nav.kw.sources'), icon: Waypoints },
  { to: '/settings/data', key: 'data', page: 'settingsData', area: 'org', label: t('settings.nav.data'), icon: Database },
]
