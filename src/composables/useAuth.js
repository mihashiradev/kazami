import { computed, reactive, ref, watch } from 'vue'
import { setActor, useSettings } from '@/composables/useSettings'
import { can } from '@/lib/rbac'
import { t } from '@/i18n'

// Session and personal profile. Demo: password and 2FA code checks are simulated,
// passwords are not saved anywhere. "Remember me" keeps the session in localStorage,
// otherwise in sessionStorage (it ends with the tab).
const SESSION_KEY = 'kazami:session:v1'
const PROFILE_KEY = 'kazami:profile:v1'
const LAST_EMAIL_KEY = 'kazami:last-email'
const MIN = 60000

const read = (storage, key) => {
  try {
    return JSON.parse(storage.getItem(key))
  } catch {
    return null
  }
}

const session = ref(read(localStorage, SESSION_KEY) ?? read(sessionStorage, SESSION_KEY))
function saveSession(value, remember) {
  session.value = value
  try {
    localStorage.removeItem(SESSION_KEY)
    sessionStorage.removeItem(SESSION_KEY)
    if (value) (remember ? localStorage : sessionStorage).setItem(SESSION_KEY, JSON.stringify(value))
  } catch {
    // without storage the session lives until reload
  }
}

// ——— Profiles: everything personal that does not belong to the organization ———
const defaultProfile = () => ({
  title: '',
  telegram: '',
  avatar: null, // data URL of the downscaled photo
  prefs: { timezone: 'org', timeFormat: 'org', startPage: '/' },
  notify: { email: true, telegram: false, onlyMine: true, quiet: false, quietFrom: '23:00', quietTo: '08:00' },
  passwordChangedAt: Date.now() - 120 * 24 * 60 * MIN,
  recoveryLeft: 8,
  sessions: null,
})
const profiles = reactive(read(localStorage, PROFILE_KEY) ?? {})
watch(profiles, (v) => localStorage.setItem(PROFILE_KEY, JSON.stringify(v)), { deep: true })

const DEMO_PLACES = { phone: 'moscow', laptop: 'spb' }

function profileOf(email) {
  if (!email) return defaultProfile()
  if (!profiles[email]) profiles[email] = defaultProfile()
  const p = profiles[email]
  // Sessions on other devices, for the demo
  p.sessions ??= [
    { id: 'phone', device: 'Safari · iPhone', placeKey: 'moscow', ip: '85.140.12.7', lastMin: 130 },
    { id: 'laptop', device: 'Firefox · Ubuntu', placeKey: 'spb', ip: '176.59.40.11', lastMin: 60 * 24 * 3 },
  ]
  // The city is a key, so that the label is in the interface language (old saved sessions too)
  for (const s of p.sessions) if (!s.placeKey && DEMO_PLACES[s.id]) s.placeKey = DEMO_PLACES[s.id]
  return p
}

function browserName() {
  const ua = navigator.userAgent
  const b = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : t('auth.browser')
  const os = /Windows/.test(ua) ? 'Windows' : /Mac OS/.test(ua) ? 'macOS' : /Android/.test(ua) ? 'Android' : /iPhone|iPad/.test(ua) ? 'iOS' : /Linux/.test(ua) ? 'Linux' : ''
  return os ? `${b} · ${os}` : b
}

export function useAuth() {
  const settings = useSettings()
  const st = settings.state

  const user = computed(() => {
    const email = session.value?.email
    const u = email && st.users.find((x) => x.email === email)
    return u && u.status === 'active' ? u : null
  })
  setActor(() => user.value?.name ?? t('auth.system'))
  const role = computed(() => (user.value ? settings.roleById(user.value.role) : null))
  const profile = computed(() => profileOf(user.value?.email))
  const allowed = (resource, need = 'read') => can(role.value, resource, need)

  // Why password sign-in is not possible (or null if it is)
  function passwordBlocked(u) {
    if (u.role === 'owner') return null // an owner can always sign in: a fallback if the IdP is unavailable
    if (!st.security.passwordLogin) return t('auth.err.passwordDisabled')
    if (st.sso.enabled && (st.sso.enforce || u.auth === 'sso')) return t('auth.err.ssoAccount')
    return null
  }

  function findUser(email) {
    const e = email.trim().toLowerCase()
    const u = st.users.find((x) => x.email === e)
    if (!u) return { error: t('auth.err.noUser') }
    if (u.status === 'invited') return { error: t('auth.err.invited') }
    if (u.status === 'disabled') return { error: t('auth.err.disabled') }
    return { user: u }
  }

  /** Step one: email and password. Returns { error } | { mfa: true } | { ok: true } */
  function checkPassword({ email, password }) {
    const { user: u, error } = findUser(email)
    if (error) return { error }
    const blocked = passwordBlocked(u)
    if (blocked) return { error: blocked, sso: true }
    if (password.length < 6) return { error: t('auth.err.wrongPassword') }
    return u.mfa ? { mfa: true, user: u } : { ok: true, user: u }
  }

  function start(u, { method, remember }) {
    localStorage.setItem(LAST_EMAIL_KEY, u.email)
    u.lastMin = 0
    saveSession({ email: u.email, method, at: Date.now(), device: browserName() }, remember)
    return profileOf(u.email).prefs.startPage || '/'
  }

  // SSO in the demo: the "IdP" returns the user by the entered email, otherwise the last one who signed in
  function ssoUser(email) {
    const e = email?.trim().toLowerCase() || localStorage.getItem(LAST_EMAIL_KEY)
    if (e) return findUser(e)
    const u = st.users.find((x) => x.status === 'active' && x.auth === 'sso')
    return u ? { user: u } : { error: t('auth.err.idpNoUser') }
  }

  function logout() {
    saveSession(null)
  }

  return {
    session,
    user,
    role,
    profile,
    allowed,
    profileOf,
    lastEmail: () => localStorage.getItem(LAST_EMAIL_KEY) ?? '',
    checkPassword,
    ssoUser,
    start,
    logout,
    // Sessions
    revokeSession(id) {
      const p = profile.value
      p.sessions = p.sessions.filter((s) => s.id !== id)
    },
    revokeOtherSessions() {
      profile.value.sessions = []
    },
    // Password and second factor
    changePassword() {
      profile.value.passwordChangedAt = Date.now()
      settings.log('settings.audit.changePassword', user.value.email)
    },
    setMfa(on) {
      user.value.mfa = on
      if (on) profile.value.recoveryLeft = 8
      settings.log(on ? 'settings.audit.enableMfa' : 'settings.audit.disableMfa', user.value.email)
    },
  }
}
