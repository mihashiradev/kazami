// The single source of navigation items: the menu and search are built from it.
import {
  House,
  MessageSquareText,
  Server,
  Container,
  ChartSpline,
  ScrollText,
  LayoutDashboard,
  Bell,
  Megaphone,
  Waypoints,
  Signpost,
  User,
  UserRound,
  Settings,
  BookOpen,
  LayoutGrid,
} from 'lucide-vue-next'
import { UNKNOWN_SOURCES } from '@/data/mock'
import { fleet } from '@/lib/fleet'
import { t } from '@/i18n'

export const MAIN_NAV = [
  { to: '/', label: t('nav.overview'), icon: House, keywords: t('nav.kw.overview') },
  { to: '/ai', label: 'Kazami AI', icon: MessageSquareText, keywords: t('nav.kw.ai') },
  { to: '/hosts', label: t('nav.hosts'), icon: Server, keywords: t('nav.kw.hosts') },
  { to: '/containers', label: t('nav.containers'), icon: Container, keywords: 'docker podman compose' },
  { to: '/metrics', label: t('nav.metrics'), icon: ChartSpline, keywords: t('nav.kw.metrics') },
  { to: '/logs', label: t('nav.logs'), icon: ScrollText, keywords: t('nav.kw.logs') },
  { to: '/dashboards', label: t('nav.dashboards'), icon: LayoutDashboard, keywords: t('nav.kw.dashboards') },
  { to: '/alerts', label: t('nav.alerts'), icon: Bell, count: fleet.firing.length, keywords: t('nav.kw.alerts') },
  { to: '/notifications', label: t('nav.notifications'), icon: Megaphone, keywords: t('nav.kw.notifications') },
  {
    to: '/sources',
    label: t('nav.sources'),
    icon: Waypoints,
    count: UNKNOWN_SOURCES.length,
    keywords: t('nav.kw.sources'),
  },
]

export const ALL_PROJECTS = { to: '/projects', label: t('nav.allProjects'), icon: LayoutGrid }

export const SETTINGS_NAV = {
  to: '/settings',
  label: t('nav.settings'),
  icon: Settings,
  keywords: t('nav.kw.settings'),
}


// Sections that are not in the menu but are found by search
export const EXTRA_PAGES = [
  { to: '/alerts/routing', label: t('nav.alertRoutes'), icon: Signpost, keywords: t('nav.kw.alertRoutes') },
  { to: '/audit', label: t('nav.audit'), icon: User, keywords: t('nav.kw.audit') },
  SETTINGS_NAV,
  { to: '/settings/orgs', label: t('nav.orgs'), icon: Settings, keywords: t('nav.kw.orgs') },
  { to: '/profile', label: t('nav.profile'), icon: UserRound, keywords: t('nav.kw.profile') },
  { to: '/help', label: t('nav.help'), icon: BookOpen, keywords: t('nav.kw.help') },
]
