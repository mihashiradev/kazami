import { watch } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import { pages } from '@backend/pages'
import PlaceholderView from './views/PlaceholderView.vue'
import StubView from './views/StubView.vue'
import { useAuth } from './composables/useAuth'
import { DEMO, isConfigured } from './data/instance'
import { t } from './i18n'
import { nextPage } from './lib/next'

// A section not yet connected to the hub shows a placeholder
const view = (name) => pages[name] ?? StubView
const page = (path, title) => ({ path, component: PlaceholderView, meta: { title } })

// Pages that only a real hub has: links from emails, the SSO test sign-in
// and the mandatory second factor
const LINK_PAGES = [
  { path: '/invite/:token', component: pages.invite, meta: { title: t('hub.invite.page'), bare: true, public: true, mfa: true } },
  { path: '/reset-password/:token', component: pages.resetPassword, meta: { title: t('hub.reset.title'), bare: true, public: true, mfa: true } },
  { path: '/sso-test', component: pages.ssoTest, meta: { title: t('auth.sso.testDone'), bare: true, public: true, mfa: true } },
  { path: '/mfa', component: pages.mfa, meta: { title: t('hub.mfa.title'), bare: true, mfa: true } },
].filter((r) => r.component)

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'overview', component: view('overview'), meta: { title: t('nav.overview') } },
    { path: '/ai/:id?', name: 'ai', component: view('ai'), meta: { title: 'Kazami AI' } },
    { path: '/hosts', component: view('hosts'), meta: { title: t('nav.hosts') } },
    { path: '/hosts/:id', component: view('host'), meta: { title: t('nav.page.host') } },
    {
      path: '/hosts/:id/containers/:name',
      component: view('container'),
      meta: { title: t('nav.page.container') },
    },
    { path: '/containers', component: view('containers'), meta: { title: t('nav.containers') } },
    { path: '/containers/:host/:name', redirect: (to) => `/hosts/${to.params.host}/containers/${to.params.name}` },
    { path: '/services', component: view('services'), meta: { title: t('nav.services') } },
    { path: '/services/:id', component: view('service'), meta: { title: t('nav.page.service') } },
    { path: '/clusters', component: view('clusters'), meta: { title: t('nav.clusters') } },
    { path: '/clusters/:id', component: view('cluster'), meta: { title: t('clusters.service.cluster') } },
    { path: '/checks', component: view('checks'), meta: { title: t('nav.checks') } },
    { path: '/checks/:id', component: view('check'), meta: { title: t('nav.page.check') } },
    { path: '/status-pages', component: view('statusPages'), meta: { title: t('nav.statusPages') } },
    // Public status page: viewed without signing in
    { path: '/status/:slug', component: view('status'), meta: { title: t('nav.page.status'), bare: true, public: true, mfa: true } },
    { path: '/metrics', component: view('metrics'), meta: { title: t('nav.metrics') } },
    { path: '/logs', component: view('logs'), meta: { title: t('nav.logs') } },
    { path: '/traces', component: view('traces'), meta: { title: t('nav.traces') } },
    { path: '/traces/:id', component: view('trace'), meta: { title: t('nav.page.trace') } },
    { path: '/dashboards', component: view('dashboards'), meta: { title: t('nav.dashboards') } },
    { path: '/dashboards/:id', component: view('dashboard'), meta: { title: t('nav.page.dashboard') } },
    { path: '/alerts', component: view('alerts'), meta: { title: t('nav.alerts') } },
    { path: '/alerts/routing', redirect: { path: '/notifications', query: { tab: 'routes' } } },
    { path: '/notifications', component: view('notifications'), meta: { title: t('nav.notifications') } },
    { path: '/notifications/:id', redirect: (to) => ({ path: '/notifications', query: { channel: to.params.id } }) },
    // Old source addresses: bookmarks and links saved on a personal "Overview"
    { path: '/sources', redirect: '/settings/sources' },
    { path: '/sources/:id', redirect: (to) => `/settings/sources/${encodeURIComponent(to.params.id)}` },
    { path: '/unknown-sources', redirect: { path: '/settings/sources', query: { state: 'unknown' } } },
    { path: '/projects', component: view('projects'), meta: { title: t('nav.page.projects') } },
    {
      // Inner project sections are nested routes, the header and tabs are shared
      path: '/projects/:id',
      component: view('project'),
      children: [
        // Until the summary is connected, a project opens on hosts
        pages.projectOverview
          ? { path: '', component: pages.projectOverview, meta: { title: t('nav.page.project'), tab: 'overview' } }
          : { path: '', redirect: (to) => `/projects/${to.params.id}/hosts` },
        { path: 'hosts', component: view('projectHosts'), meta: { title: t('nav.page.projectHosts'), tab: 'hosts' } },
        { path: 'services', component: view('projectServices'), meta: { title: t('nav.page.projectServices'), tab: 'services' } },
        { path: 'containers', component: view('projectContainers'), meta: { title: t('nav.page.projectContainers'), tab: 'containers' } },
        { path: 'checks', component: view('projectChecks'), meta: { title: t('nav.page.projectChecks'), tab: 'checks' } },
        { path: 'alerts', component: view('projectAlerts'), meta: { title: t('nav.page.projectAlerts'), tab: 'alerts' } },
        { path: 'sources', component: view('projectSources'), meta: { title: t('nav.page.projectSources'), tab: 'sources' } },
        { path: 'settings', component: view('projectSettings'), meta: { title: t('nav.page.projectSettings'), tab: 'settings' } },
      ],
    },
    { path: '/audit', component: view('audit'), meta: { title: t('nav.audit') } },
    {
      // Organization settings: sections are nested routes
      path: '/settings',
      component: () => import('./views/SettingsView.vue'),
      children: [
        { path: '', component: view('settingsGeneral'), meta: { title: t('nav.settings'), section: 'general' } },
        { path: 'orgs', component: view('settingsOrgs'), meta: { title: t('settings.nav.orgs'), section: 'orgs' } },
        { path: 'users', component: view('settingsUsers'), meta: { title: t('nav.page.users'), section: 'users' } },
        { path: 'roles', component: view('settingsRoles'), meta: { title: t('nav.page.roles'), section: 'roles' } },
        { path: 'sso', component: view('settingsSso'), meta: { title: t('nav.page.sso'), section: 'sso' } },
        { path: 'ai', component: view('settingsAi'), meta: { title: t('nav.page.aiSettings'), section: 'ai' } },
        { path: 'api', component: view('settingsApi'), meta: { title: t('nav.page.api'), section: 'api' } },
        { path: 'security', component: view('settingsSecurity'), meta: { title: t('nav.page.security'), section: 'security' } },
        { path: 'sources', component: view('sources'), meta: { title: t('settings.nav.sources'), section: 'sources', controls: true } },
        // id as a component prop: the leaving page must not lose its source while it fades out
        { path: 'sources/:id', component: view('source'), props: true, meta: { title: t('nav.page.source'), section: 'sources', controls: true } },
        { path: 'data', component: view('settingsData'), meta: { title: t('nav.page.data'), section: 'data' } },
      ],
    },
    { path: '/profile', component: view('profile'), meta: { title: t('nav.profile'), personal: true } },
    // Sign-in: no menu and no session check
    { path: '/login', component: () => import('./views/LoginView.vue'), meta: { title: t('nav.page.login'), bare: true, public: true } },
    // The first setup wizard: while the hub is not set up; in the demo, a test run from the sign-in page
    { path: '/setup', component: () => import('./views/SetupView.vue'), meta: { title: t('setup.title'), bare: true, public: true } },
    {
      path: '/logout',
      component: PlaceholderView,
      meta: { public: true, mfa: true },
      beforeEnter: async (to) => {
        try {
          await useAuth().logout()
        } catch (e) {
          window.alert(e.text ?? String(e)) // the session is alive: silently staying on the page would be dangerous
          return false
        }
        return { path: '/login', query: to.query.next ? { next: to.query.next } : {} }
      },
    },
    ...LINK_PAGES,
    { path: '/help/:slug?', component: view('help'), meta: { title: t('nav.help'), personal: true } },
    page('/:pathMatch(.*)*', t('nav.page.notFound')),
  ],
  scrollBehavior: () => ({ top: 0 }),
})

const signIn = (to) => ({ path: '/login', query: to.fullPath !== '/' ? { next: to.fullPath } : {} })

// Without a session go to sign-in, remembering the destination; with a session the sign-in page is not needed
router.beforeEach((to) => {
  // Hub not set up yet: everything leads to the wizard; once set up, the wizard opens only in the demo
  const setup = to.path === '/setup'
  if (!isConfigured()) return setup ? undefined : '/setup'
  if (setup) return DEMO && to.query.test === '1' ? undefined : '/login'

  const auth = useAuth()
  const signedIn = !!auth.user.value
  if (!signedIn) return to.meta.public ? undefined : signIn(to)
  // The organization requires a second factor: until there is one, only its setup is open
  if (auth.mustSetupMfa.value) return to.meta.mfa ? undefined : '/mfa'
  if (to.path === '/mfa') return '/'
  // ?next= is needed here too: the person's language differs, so the page reloads after sign-in
  if (to.path === '/login') return nextPage(to.query) || auth.profile.value.prefs.startPage || '/'
  // A person without an organization sees only their profile and help
  if (!auth.org.value && !to.meta.public && !to.meta.personal) return '/profile'
})

// The session ended or the rules changed while the page was open
watch(useAuth().expired, (gone) => {
  const now = router.currentRoute.value
  if (gone && !now.meta.public) router.push(signIn(now))
})
watch(useAuth().mustSetupMfa, (must) => {
  if (must && !router.currentRoute.value.meta.mfa) router.push('/mfa')
})

router.afterEach((to) => {
  document.title = `${to.meta.title ?? 'Kazami'} · Kazami`
})
