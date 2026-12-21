import { createRouter, createWebHistory } from 'vue-router'
import OverviewView from './views/OverviewView.vue'
import PlaceholderView from './views/PlaceholderView.vue'
import { useAuth } from './composables/useAuth'
import { isConfigured } from './data/instance'
import { t } from './i18n'

const page = (path, title) => ({ path, component: PlaceholderView, meta: { title } })

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'overview', component: OverviewView, meta: { title: t('nav.overview') } },
    { path: '/ai/:id?', name: 'ai', component: () => import('./views/AiView.vue'), meta: { title: 'Kazami AI' } },
    { path: '/hosts', component: () => import('./views/HostsView.vue'), meta: { title: t('nav.hosts') } },
    { path: '/hosts/:id', component: () => import('./views/HostView.vue'), meta: { title: t('nav.page.host') } },
    {
      path: '/hosts/:id/containers/:name',
      component: () => import('./views/ContainerView.vue'),
      meta: { title: t('nav.page.container') },
    },
    { path: '/containers', component: () => import('./views/ContainersView.vue'), meta: { title: t('nav.containers') } },
    { path: '/containers/:host/:name', redirect: (to) => `/hosts/${to.params.host}/containers/${to.params.name}` },
    { path: '/metrics', component: () => import('./views/MetricsView.vue'), meta: { title: t('nav.metrics') } },
    { path: '/logs', component: () => import('./views/LogsView.vue'), meta: { title: t('nav.logs') } },
    { path: '/dashboards', component: () => import('./views/DashboardsView.vue'), meta: { title: t('nav.dashboards') } },
    { path: '/dashboards/:id', component: () => import('./views/DashboardView.vue'), meta: { title: t('nav.page.dashboard') } },
    { path: '/alerts', component: () => import('./views/AlertsView.vue'), meta: { title: t('nav.alerts') } },
    { path: '/alerts/routing', redirect: { path: '/notifications', query: { tab: 'routes' } } },
    { path: '/notifications', component: () => import('./views/NotificationsView.vue'), meta: { title: t('nav.notifications') } },
    { path: '/notifications/:id', redirect: (to) => ({ path: '/notifications', query: { channel: to.params.id } }) },
    { path: '/sources', component: () => import('./views/SourcesView.vue'), meta: { title: t('nav.sources') } },
    { path: '/sources/:id', component: () => import('./views/SourceView.vue'), meta: { title: t('nav.page.source') } },
    { path: '/unknown-sources', redirect: { path: '/sources', query: { state: 'unknown' } } },
    { path: '/projects', component: () => import('./views/ProjectsView.vue'), meta: { title: t('nav.page.projects') } },
    {
      // Inner project sections are nested routes, the header and tabs are shared
      path: '/projects/:id',
      component: () => import('./views/ProjectView.vue'),
      children: [
        { path: '', component: () => import('./views/project/ProjectOverview.vue'), meta: { title: t('nav.page.project'), tab: 'overview' } },
        { path: 'hosts', component: () => import('./views/project/ProjectHosts.vue'), meta: { title: t('nav.page.projectHosts'), tab: 'hosts' } },
        { path: 'containers', component: () => import('./views/project/ProjectContainers.vue'), meta: { title: t('nav.page.projectContainers'), tab: 'containers' } },
        { path: 'alerts', component: () => import('./views/project/ProjectAlerts.vue'), meta: { title: t('nav.page.projectAlerts'), tab: 'alerts' } },
        { path: 'sources', component: () => import('./views/project/ProjectSources.vue'), meta: { title: t('nav.page.projectSources'), tab: 'sources' } },
        { path: 'settings', component: () => import('./views/project/ProjectSettings.vue'), meta: { title: t('nav.page.projectSettings'), tab: 'settings' } },
      ],
    },
    page('/audit', t('nav.audit')),
    {
      // Organization settings: sections are nested routes
      path: '/settings',
      component: () => import('./views/SettingsView.vue'),
      children: [
        { path: '', component: () => import('./views/settings/SettingsGeneral.vue'), meta: { title: t('nav.settings'), section: 'general' } },
        { path: 'orgs', component: () => import('./views/settings/SettingsOrgs.vue'), meta: { title: t('nav.orgs'), section: 'orgs' } },
        { path: 'users', component: () => import('./views/settings/SettingsUsers.vue'), meta: { title: t('nav.page.users'), section: 'users' } },
        { path: 'roles', component: () => import('./views/settings/SettingsRoles.vue'), meta: { title: t('nav.page.roles'), section: 'roles' } },
        { path: 'sso', component: () => import('./views/settings/SettingsSso.vue'), meta: { title: t('nav.page.sso'), section: 'sso' } },
        { path: 'ai', component: () => import('./views/settings/SettingsAi.vue'), meta: { title: t('nav.page.aiSettings'), section: 'ai' } },
        { path: 'api', component: () => import('./views/settings/SettingsApi.vue'), meta: { title: t('nav.page.api'), section: 'api' } },
        { path: 'security', component: () => import('./views/settings/SettingsSecurity.vue'), meta: { title: t('nav.page.security'), section: 'security' } },
        { path: 'data', component: () => import('./views/settings/SettingsData.vue'), meta: { title: t('nav.page.data'), section: 'data' } },
      ],
    },
    { path: '/profile', component: () => import('./views/ProfileView.vue'), meta: { title: t('nav.profile') } },
    // Sign-in: no menu and no session check
    { path: '/login', component: () => import('./views/LoginView.vue'), meta: { title: t('nav.page.login'), bare: true, public: true } },
    // The first setup wizard: while the hub is not set up; in the demo, a test run from the sign-in page
    { path: '/setup', component: () => import('./views/SetupView.vue'), meta: { title: t('setup.title'), bare: true, public: true } },
    {
      path: '/logout',
      component: PlaceholderView,
      meta: { public: true },
      beforeEnter: () => {
        useAuth().logout()
        return '/login'
      },
    },
    { path: '/help/:slug?', component: () => import('./views/HelpView.vue'), meta: { title: t('nav.help') } },
    page('/:pathMatch(.*)*', t('nav.page.notFound')),
  ],
  scrollBehavior: () => ({ top: 0 }),
})

// Without a session go to sign-in, remembering the destination; with a session the sign-in page is not needed
router.beforeEach((to) => {
  // Hub not set up yet: everything leads to the wizard; once set up, the wizard opens only in test mode
  const configured = isConfigured()
  if (!configured && to.path !== '/setup') return '/setup'
  if (configured && to.path === '/setup' && to.query.test !== '1') return '/login'
  if (to.path === '/setup') return
  const auth = useAuth()
  const signedIn = !!auth.user.value
  if (!signedIn && !to.meta.public) return { path: '/login', query: to.fullPath !== '/' ? { next: to.fullPath } : {} }
  if (signedIn && to.path === '/login') return auth.profile.value.prefs.startPage || '/'
})

router.afterEach((to) => {
  document.title = `${to.meta.title ?? 'Kazami'} · Kazami`
})
