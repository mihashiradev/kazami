import { computed, reactive, ref, watch, watchEffect } from 'vue'
import { setActor, useSettings } from '@/composables/useSettings'
import { roleLabel, useProjects } from '@/composables/useProjects'
import { can } from '@/lib/rbac'
import { ssoLabel } from '@/lib/ssoProviders'
import { setTimeView } from '@/lib/time'
import { seeded } from '@/lib/random'
import { setLocale, t } from '@/i18n'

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
  avatar: '', // data URL of the downscaled photo
  prefs: { timezone: 'org', timeFormat: 'org', startPage: '/' },
  notify: { email: false, telegram: false, onlyMine: true, quiet: false, quietFrom: '23:00', quietTo: '08:00' },
  passwordChangedAt: Date.now() - 120 * 24 * 60 * MIN,
  recoveryLeft: 8,
  sessions: null,
})
const profiles = reactive(read(localStorage, PROFILE_KEY) ?? {})
watch(profiles, (v) => localStorage.setItem(PROFILE_KEY, JSON.stringify(v)), { deep: true })

const wait = (ms) => new Promise((r) => setTimeout(r, ms))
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

const codes = () => {
  const rnd = seeded(`codes${Date.now()}`)
  const part = () => Array.from({ length: 4 }, () => 'abcdefghjkmnpqrstuvwxyz23456789'[Math.floor(rnd() * 31)]).join('')
  return Array.from({ length: 10 }, () => `${part()}-${part()}`)
}
/** A refusal in the same form as the hub's */
const refuse = (message, extra = {}) => Object.assign(new Error(message), { text: message, fields: {}, ...extra })

const settings = useSettings()
const st = settings.state
let pending = null // who has entered a password and is waiting for the 2FA code

const user = computed(() => {
  const email = session.value?.email
  const u = email && st.users.find((x) => x.email === email)
  return u && u.status === 'active' ? u : null
})
setActor(() => user.value?.name ?? t('auth.system'))
const role = computed(() => (user.value ? settings.roleById(user.value.role) : null))
const profile = computed(() => profileOf(user.value?.email))

watchEffect(() => {
  const { timezone, timeFormat } = profile.value.prefs
  setTimeView({
    timeZone: timezone === 'org' ? st.org.timezone : timezone,
    hour12: (timeFormat === 'org' ? st.org.timeFormat : timeFormat) === '12',
  })
})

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
  if (!u) throw refuse(t('auth.err.noUser'))
  if (u.status === 'invited') throw refuse(t('auth.err.invited'))
  if (u.status === 'disabled') throw refuse(t('auth.err.disabled'))
  return u
}

/** Start a session: called by sign-in and the setup wizard */
export function startSession(u, { method, remember }) {
  localStorage.setItem(LAST_EMAIL_KEY, u.email)
  u.lastMin = 0
  saveSession({ email: u.email, method, at: Date.now(), device: browserName() }, remember)
}

const sessions = computed(() => {
  const now = session.value
  return [
    ...(now ? [{ id: 'current', current: true, device: now.device, method: now.method, at: now.at, lastAt: Date.now(), place: '', ip: '' }] : []),
    ...profile.value.sessions.map((s) => ({ ...s, current: false, place: s.placeKey ? t(`auth.place.${s.placeKey}`) : s.place, lastAt: Date.now() - s.lastMin * MIN })),
  ]
})

export function useAuth() {
  const projects = useProjects()
  return {
    user,
    org: computed(() => st.org),
    role,
    profile,
    policy: computed(() => ({
      passwordMin: st.security.passwordMin,
      mfaRequired: st.security.mfa === 'all' || (st.security.mfa === 'admins' && ['owner', 'admin'].includes(user.value?.role)),
      ssoManaged: st.sso.enabled && user.value?.auth === 'sso',
    })),
    projects: computed(() =>
      projects.projects.value
        .map((p) => ({ ...p, member: p.members.find((m) => m.email === user.value?.email) }))
        .filter((p) => p.member)
        .map((p) => ({ id: p.id, name: p.name, letter: p.letter, tint: p.tint, role: roleLabel(p.member.role) })),
    ),
    allowed: (resource, need = 'read') => can(role.value, resource, need),
    profileOf,
    expired: ref(false),
    aiOn: computed(() => st.ai.enabled && can(role.value, 'ai')),
    mustSetupMfa: ref(false),
    saveError: ref(''),
    reload: async () => {},

    // ——— Sign-in ———
    sso: computed(() => st.sso.enabled && { label: st.sso.protocol === 'saml' ? 'SSO (SAML)' : ssoLabel(st.sso.provider) }),
    ssoByEmail: ref(false),
    loadSso: async () => {},
    findSso: async () => {},
    pendingLink: async () => {
      throw refuse(t('auth.sso.err.expired'))
    },
    forgetLink: () => {},
    passwordAllowed: computed(() => st.security.passwordLogin || !st.sso.enabled),
    lastEmail: () => localStorage.getItem(LAST_EMAIL_KEY) ?? '',
    async login({ email, password, remember }) {
      await wait(650)
      const u = findUser(email)
      const blocked = passwordBlocked(u)
      if (blocked) throw refuse(blocked, { sso: true })
      if (password.length < 6) throw refuse(t('auth.err.wrongPassword'))
      if (u.mfa) pending = { u, remember }
      else startSession(u, { method: 'password', remember })
      return { mfa: u.mfa }
    },
    async confirmLogin() {
      await wait(500)
      startSession(pending.u, { method: 'password', remember: pending.remember })
    },
    // the "IdP" returns the user by the entered email, otherwise the last one who signed in
    async loginSso(email, remember) {
      await wait(1300) // "redirect" to the IdP and back
      const e = email?.trim() || localStorage.getItem(LAST_EMAIL_KEY)
      const u = e ? findUser(e) : st.users.find((x) => x.status === 'active' && x.auth === 'sso')
      if (!u) throw refuse(t('auth.err.idpNoUser'))
      startSession(u, { method: 'sso', remember })
    },
    forgotPassword: () => wait(700),
    async logout() {
      saveSession(null)
    },
    rename: (name) => (user.value.name = name),
    setLanguage: async (lang) => setLocale(lang),

    // ——— Password and second factor ———
    async changePassword() {
      profile.value.passwordChangedAt = Date.now()
      settings.log('settings.audit.changePassword', user.value.email)
    },
    async startMfa() {
      const rnd = seeded(`${user.value.email}${Date.now()}`)
      const secret = Array.from({ length: 32 }, () => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'[Math.floor(rnd() * 32)]).join('')
      return { secret, uri: `otpauth://totp/Kazami:${user.value.email}?secret=${secret}&issuer=Kazami` }
    },
    async confirmMfa() {
      const list = codes()
      user.value.mfa = true
      profile.value.recoveryLeft = list.length
      settings.log('settings.audit.enableMfa', user.value.email)
      return list
    },
    async disableMfa() {
      user.value.mfa = false
      settings.log('settings.audit.disableMfa', user.value.email)
    },
    async newRecoveryCodes() {
      const list = codes()
      profile.value.recoveryLeft = list.length
      return list
    },

    // ——— Sessions ———
    sessions,
    loadSessions: async () => {},
    async revokeSession(id) {
      profile.value.sessions = profile.value.sessions.filter((s) => s.id !== id)
    },
    async revokeOtherSessions() {
      profile.value.sessions = []
    },
  }
}
