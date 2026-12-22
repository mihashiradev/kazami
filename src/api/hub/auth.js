// @ts-check
import { computed, reactive, ref, shallowRef, toRefs } from 'vue'
import { api, onAccessChange, setCsrf } from '../client'
import { savedAt, useAutosave } from './autosave'
import { dropPush, renewPush } from './push'
import { can, systemRole } from '@/lib/rbac'
import { ssoLabel } from '@/lib/ssoProviders'
import { setTimeView } from '@/lib/time'
import { locale, setLocale, t } from '@/i18n'

// Sign-in, session and personal profile. The session is in a cookie that the page does not see.
/** @typedef {import('../types').components['schemas']['Me']} Me */

const LAST_EMAIL_KEY = 'kazami:last-email'

const me = shallowRef(/** @type {Me | null} */ (null))
const expired = ref(false) // the session ended by itself, not by the "Sign out" button
const sessions = ref(/** @type {any[]} */ ([]))
let version = 0
let challenge = ''
let linking = false // the password is entered to link the account to the provider sign-in

// ——— Profile: the screen edits these objects, changes go to the hub by themselves ———
const person = reactive({ name: '', title: '', telegram: '', avatar: '' })
const prefs = reactive({ timezone: 'org', timeFormat: 'org', startPage: '/' })
const notify = reactive({ email: false, telegram: false, onlyMine: true, quiet: false, quietFrom: '23:00', quietTo: '08:00' })
const passwordChangedAt = ref(/** @type {number | null} */ (null))
const recoveryLeft = ref(0)
const projects = ref(/** @type {any[]} */ ([])) // my roles in projects, filled by projects.js
const profile = reactive({ ...toRefs(person), prefs, notify, passwordChangedAt, recoveryLeft })

const TELEGRAM = /^@?[a-zA-Z0-9_]{5,32}$/
const CLOCK = /^([01]\d|2[0-3]):[0-5]\d$/

async function updateMe(body) {
  const send = () => api('patch', '/me', { body, version })
  const fresh = await send().catch(async (e) => {
    if (e.code !== 'version_mismatch') throw e
    // The profile was changed in another tab: your own field wins, the others are left alone
    version = (await api('get', '/me')).version
    return send()
  })
  version = fresh.version
  me.value = fresh
}

const savers = {
  person: useAutosave(person, updateMe, {
    valid: (k, v) => (k === 'name' ? !!v.trim() : k === 'telegram' ? !v || TELEGRAM.test(v) : true),
    undo: ['avatar'],
  }),
  prefs: useAutosave(prefs, async (patch) => {
    for (const [key, value] of Object.entries(patch)) await api('patch', '/me/prefs/{key}', { params: { key }, body: { value } })
    applyTime()
  }),
  notify: useAutosave(notify, (body) => api('patch', '/me/notify', { body }), {
    valid: (k, v) => !k.startsWith('quietF') && !k.startsWith('quietT') ? true : CLOCK.test(v),
  }),
}
const saveError = computed(() => Object.values(savers).map((s) => s.error.value).find(Boolean) ?? '')
const flush = () => Promise.all(Object.values(savers).map((s) => s.flush()))

function applyTime() {
  const o = me.value?.org
  setTimeView({
    timeZone: prefs.timezone === 'org' ? o?.timezone : prefs.timezone,
    hour12: (prefs.timeFormat === 'org' ? o?.timeFormat : prefs.timeFormat) === '12',
  })
}

/** @param {Me} m */
function show(m) {
  me.value = m
  version = m.version
  expired.value = false
  setCsrf(m.csrfToken)
  localStorage.setItem(LAST_EMAIL_KEY, m.email)
  savers.person.reset({ name: m.name, title: m.title, telegram: m.telegram, avatar: m.avatar })
  savers.prefs.reset({ timezone: 'org', timeFormat: 'org', startPage: '/', ...pick(m.prefs, ['timezone', 'timeFormat', 'startPage']) })
  savers.notify.reset(m.notify)
  passwordChangedAt.value = m.passwordChangedAt ? Date.parse(m.passwordChangedAt) : null
  recoveryLeft.value = m.mfa.recoveryLeft
  applyTime()
  // The language is stored in the profile: on a new device we switch to it
  if (m.lang !== locale) setLocale(m.lang)
}
/** Personal settings from the hub as they were at the last profile load */
const savedPrefs = () => me.value?.prefs ?? {}
const pick = (from, keys) => Object.fromEntries(keys.filter((k) => from?.[k] != null).map((k) => [k, from[k]]))

function forget() {
  me.value = null
  sessions.value = []
  setCsrf('')
}

async function reload() {
  const known = me.value
  try {
    show(await api('get', '/me'))
    if (!known) renewPush().catch(() => {}) // failed — try again at the next sign-in
  } catch (e) {
    if (e.code !== 'unauthorized') throw e
    forget()
  }
}

onAccessChange({
  unauthorized() {
    if (!me.value) return
    forget()
    expired.value = true
  },
  mfaRequired() {
    if (me.value && !me.value.mfa.required) me.value = { ...me.value, mfa: { ...me.value.mfa, required: true } }
  },
})

const user = computed(() => {
  const m = me.value
  if (!m) return null
  return { id: m.id, name: person.name || m.name, email: m.email, role: m.org?.role ?? '', auth: m.auth, mfa: m.mfa.enabled, createdAt: Date.parse(m.createdAt) }
})
const org = computed(() => me.value?.org ?? null)
const role = computed(() => {
  const o = org.value
  return o && { id: o.role, name: o.roleName, description: '', ...systemRole(o.role), perms: o.permissions }
})
const policy = computed(() => ({
  passwordMin: me.value?.passwordMin ?? 12,
  mfaRequired: !!me.value?.mfa.required,
  ssoManaged: me.value?.auth === 'sso',
}))
const ssoWays = ref('none')
const ssoOption = shallowRef(/** @type {{ url: string, label: string } | null} */ (null))
/** Kazami AI is on in the organization and available to the role */
const aiOn = computed(() => !!org.value?.ai && can(role.value, 'ai'))
/** Looks after the hub itself: its state and backups. These are the owners of the first organization */
const hubOwner = computed(() => !!me.value?.hubOwner)
const mustSetupMfa = computed(() => !!me.value && me.value.mfa.required && !me.value.mfa.enabled)

export function useAuth() {
  return {
    user,
    savedPrefs,
    org,
    role,
    profile: computed(() => profile),
    policy,
    projects,
    allowed: (resource, need = 'read') => can(role.value, resource, need),
    profileOf: (email) => (email === me.value?.email ? profile : { avatar: '' }),
    expired,
    hubOwner,
    aiOn,
    mustSetupMfa,
    saveError,
    savedAt,
    reload,

    // ——— Sign-in ———
    sso: computed(() => ssoOption.value),
    /** Several organizations have single sign-on: the hub finds the right one by the email domain */
    ssoByEmail: computed(() => ssoWays.value === 'many'),
    passwordAllowed: computed(() => true), // the owner can always sign in with a password
    /** Which single sign-on to offer. org is the organization's short name from the page address */
    async loadSso(org) {
      const { ways, option } = await api('get', '/auth/sso', { query: { org } })
      ssoWays.value = ways
      ssoOption.value = option && { url: option.url, label: ssoLabel(option.provider) }
    },
    async findSso(email) {
      const option = await api('post', '/auth/sso/find', { body: { email } })
      ssoOption.value = { url: option.url, label: ssoLabel(option.provider) }
    },
    /** Whose provider sign-in is waiting for a password: { email, orgName } */
    async pendingLink() {
      const link = await api('get', '/auth/sso/link')
      linking = true
      return link
    },
    /** Changed their mind about linking: the usual sign-in follows */
    forgetLink: () => (linking = false),
    lastEmail: () => localStorage.getItem(LAST_EMAIL_KEY) ?? '',
    /** Email and password. Returns { mfa }: whether a code is also needed */
    async login({ email, password, remember }) {
      const r = await api('post', '/auth/login', { body: { email, password, remember, ...(linking && { link: true }) } }).catch((e) => {
        throw Object.assign(e, { sso: e.code === 'password_login_disabled' })
      })
      challenge = r.challenge ?? ''
      if (!r.mfaRequired) (linking = false), await reload()
      return { mfa: r.mfaRequired }
    },
    async confirmLogin(code) {
      await api('post', '/auth/mfa', { body: { challenge, code, ...(linking && { link: true }) } })
      challenge = ''
      linking = false
      await reload()
    },
    /** Takes you to the provider's page, so the promise never resolves */
    loginSso(_email, remember, next) {
      const url = new URL(ssoOption.value?.url ?? '/login', location.origin)
      if (remember) url.searchParams.set('remember', '1')
      if (next) url.searchParams.set('next', next)
      location.assign(url)
      return new Promise(() => {})
    },
    forgotPassword: (email) => api('post', '/auth/password/forgot', { body: { email } }),
    async logout() {
      if (!me.value) return
      await flush()
      await dropPush().catch(() => {}) // the hub forgets the device together with the session
      await api('post', '/auth/logout').catch((e) => {
        if (e.code !== 'unauthorized') throw e
      })
      forget()
      expired.value = false
    },

    async setLanguage(lang) {
      await flush()
      await updateMe({ lang })
      setLocale(lang)
    },

    rename: (name) => (person.name = name),

    // ——— Password and second factor ———
    async changePassword(current, next) {
      await api('post', '/me/password', { body: { current, next } })
      passwordChangedAt.value = Date.now()
    },
    startMfa: () => api('post', '/me/mfa/totp/start'),
    /** Checks the code and returns the backup codes; the profile updates after reload() */
    confirmMfa: async (code) => (await api('post', '/me/mfa/totp/confirm', { body: { code } })).recoveryCodes,
    async disableMfa(password) {
      await api('delete', '/me/mfa', { body: { password } })
      await reload()
    },
    async newRecoveryCodes(password) {
      const { recoveryCodes } = await api('post', '/me/mfa/recovery-codes', { body: { password } })
      recoveryLeft.value = recoveryCodes.length
      return recoveryCodes
    },

    // ——— Sessions ———
    sessions,
    async loadSessions() {
      const { items } = await api('get', '/me/sessions')
      sessions.value = items.map((s) => ({ ...s, place: '', at: Date.parse(s.createdAt), lastAt: Date.parse(s.lastSeenAt) }))
    },
    async revokeSession(id) {
      await api('delete', '/me/sessions/{id}', { params: { id } })
      sessions.value = sessions.value.filter((s) => s.id !== id)
    },
    async revokeOtherSessions() {
      await api('delete', '/me/sessions/others')
      sessions.value = sessions.value.filter((s) => s.current)
    },
  }
}
