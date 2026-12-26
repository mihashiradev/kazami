import { computed, reactive, ref, watch } from 'vue'
import { systemRoles } from '@/lib/rbac'
import { providerById } from '@/data/llm'
import { seeded } from '@/lib/random'
import { amountKey, byAmount, only } from '@/data/amountMock'
import { emptyStorage, validate as validateStorage } from '@/data/s3'
import { relocalize, t, te } from '@/i18n'
import { demoName, relocalizeNames } from '@/lib/people'

// Organization settings: users, roles, SSO, LLM keys, API tokens,
// security, retention and backups. Everything is saved at once; the hub keeps secrets (keys,
// client secret) encrypted, the interface sees only the last characters.

// The backup storage is already set up in the demo
function storageSeed() {
  const s = emptyStorage()
  Object.assign(s.aws, { bucket: 'kazami-backups', accessKeyId: 'AKIAIOSFODNN7EXAMPLE', secret: { last4: 'EKEY', setAt: Date.now() - 64 * 86400000 } })
  s.r2.secret = s.s3.secret = null
  return { ...s, lastTest: { ok: true, at: Date.now() - 3 * 3600000, provider: 'aws', fingerprint: null, ms: 84, by: demoName('danil') } }
}

export const ME = { name: demoName('danil'), email: 'danil@kazami.local' }

const DAY = 86400000
const user = (name, email, role, extra = {}) => ({
  id: email,
  name,
  email,
  role,
  status: 'active',
  auth: 'sso',
  mfa: true,
  lastMin: 60,
  createdAt: Date.now() - 200 * DAY,
  ...extra,
})

function seeds() {
  const now = Date.now()
  return {
    org: {
      name: 'Kazami',
      slug: 'kazami',
      timezone: 'Europe/Moscow',
      weekStart: 1,
      timeFormat: '24',
      workloads: 'services', // what is in the menu: services | containers
      publicUrl: 'https://hub.kazami.local',
      supportEmail: 'sre@kazami.local',
    },
    users: only([
      user(demoName('danil'), 'danil@kazami.local', 'owner', { lastMin: 0, createdAt: now - 410 * DAY, auth: 'password' }),
      user(demoName('anna'), 'anna@kazami.local', 'admin', { lastMin: 12 }),
      user(demoName('igor'), 'igor@kazami.local', 'editor', { lastMin: 95 }),
      user(demoName('maria'), 'maria@kazami.local', 'oncall', { lastMin: 60 * 26 }),
      user(demoName('oleg'), 'oleg@kazami.local', 'editor', { lastMin: 240, mfa: false }),
      user(demoName('ksenia'), 'ksenia@kazami.local', 'viewer', { lastMin: 60 * 24 * 6 }),
      user(demoName('timur'), 'timur@kazami.local', 'editor', { status: 'disabled', lastMin: 60 * 24 * 48, disabledAt: now - 40 * DAY }),
      user('pavel', 'pavel@contractor.io', 'viewer', { status: 'invited', auth: 'password', mfa: false, lastMin: null, invitedAt: now - 2 * DAY, invitedBy: demoName('igor') }),
    ], { partial: ['danil@kazami.local', 'anna@kazami.local', 'pavel@contractor.io'], min: ['danil@kazami.local'], empty: ['danil@kazami.local'] }),
    roles: [
      ...systemRoles(),
      ...byAmount([{
        id: 'oncall',
        name: t('settings.demo.oncallName'),
        system: false,
        description: t('settings.demo.oncallDescription'),
        perms: {
          hosts: 'read',
          telemetry: 'read',
          dashboards: 'read',
          alerts: 'read',
          incidents: 'write',
          notifications: 'read',
          sources: 'read',
          ai: 'write',
          projects: 'read',
          users: 'none',
          org: 'none',
        },
      }], { min: [], empty: [] }),
    ],
    sso: {
      enabled: byAmount(true, { partial: false, min: false, empty: false }),
      protocol: 'oidc',
      provider: 'keycloak',
      oidc: {
        issuer: 'https://sso.kazami.local/realms/main',
        clientId: 'kazami-hub',
        secret: { last4: '9f2c', setAt: now - 90 * DAY },
        scopes: ['openid', 'profile', 'email', 'groups'],
        claimEmail: 'email',
        claimName: 'name',
        claimGroups: 'groups',
      },
      saml: { metadataUrl: '', entityId: 'https://hub.kazami.local/saml', fingerprint: '' },
      jit: true,
      defaultRole: 'viewer',
      enforce: false,
      domains: ['kazami.local'],
      mappings: [
        { id: 'm1', group: 'sre', role: 'admin' },
        { id: 'm2', group: 'backend', role: 'editor' },
        { id: 'm3', group: 'on-call', role: 'oncall' },
        { id: 'm4', group: 'contractors', role: 'viewer' },
      ],
      lastTest: { ok: true, at: now - 3 * DAY, by: demoName('anna') },
    },
    ai: {
      enabled: byAmount(true, { min: false, empty: false }),
      providers: {
        anthropic: { key: { last4: 'Xk2Q', addedAt: now - 60 * DAY, by: demoName('danil') }, status: 'ok', checkedAt: now - 2 * 3600000 },
        openai: { key: null, status: null },
        google: { key: null, status: null },
        local: { key: null, status: null, baseUrl: '' },
      },
      model: { provider: 'anthropic', id: 'claude-sonnet-5-6' },
      fastModel: { provider: 'anthropic', id: 'claude-haiku-5-5' },
      data: { sendLogs: true, maskSecrets: true, sendIps: false },
      limits: { monthlyUsd: 50, perUserDaily: 50 },
      usage: { monthUsd: 21.4, requests: 340, topUser: demoName('anna') },
    },
    apiTokens: only([
      { id: 'at1', name: 'Terraform', scope: 'write', prefix: 'kz_api_4fQm', createdBy: demoName('anna'), createdAt: now - 120 * DAY, expiresAt: null, lastUsedMin: 35 },
      { id: 'at2', name: t('settings.demo.tokenGrafana'), scope: 'read', prefix: 'kz_api_Zp7c', createdBy: demoName('danil'), createdAt: now - 70 * DAY, expiresAt: now + 295 * DAY, lastUsedMin: 1 },
      { id: 'at3', name: t('settings.demo.tokenCi'), scope: 'write', prefix: 'kz_api_b2Lr', createdBy: demoName('igor'), createdAt: now - 20 * DAY, expiresAt: now + 10 * DAY, lastUsedMin: 60 * 5 },
    ], { partial: ['at2'], min: [], empty: [] }),
    security: {
      passwordLogin: true,
      passwordMin: 12,
      mfa: 'admins', // off | admins | all
      sessionHours: 12,
      idleMinutes: 60,
      ipAllowlist: [],
      auditDays: 365,
    },
    // Mail server: invites, password reset, email notifications. The password is on the hub, only its tail is here
    mail: {
      enabled: byAmount(true, { min: false, empty: false }),
      host: 'smtp.kazami.local',
      port: 587,
      security: 'starttls',
      user: 'kazami',
      password: { last4: 'q7Rk', setAt: now - 150 * DAY },
      from: 'kazami@kazami.local',
      lastTest: { ok: true, at: now - 12 * DAY, by: demoName('anna') },
    },
    data: {
      traces: true, // the hub accepts traces
      checks: true, // the hub and agents check addresses
      retention: { metrics: 30, logs: 14, traces: 7 },
      downsample: { enabled: true, afterDays: 7, step: '5m' },
      backups: {
        enabled: byAmount(true, { min: false, empty: false }),
        schedule: 'daily',
        time: '03:00',
        storage: storageSeed(),
        keep: 14,
        history: Array.from({ length: byAmount(5, { partial: 1, min: 0, empty: 0 }) }, (_, i) => ({
          id: `b${i}`,
          at: new Date(new Date(now - (i + 1) * DAY).setHours(3, 0, 0, 0)).getTime(),
          sizeGb: +(11.2 + i * -0.3 + (i === 2 ? 0.1 : 0)).toFixed(1),
          ok: i !== 3,
          error: i === 3 ? 'settings.demo.backupRetried' : null,
          retried: i === 3,
        })),
      },
    },
    audit: [],
  }
}

// ——— Storage ———
const KEY = amountKey('kazami:settings:v1')
function load() {
  try {
    const raw = window.localStorage.getItem(KEY)
    if (raw) {
      const saved = { ...seeds(), ...JSON.parse(raw) }
      // System roles are named in the current interface language
      const sys = Object.fromEntries(systemRoles().map((r) => [r.id, r]))
      for (const r of saved.roles ?? []) if (r.system && sys[r.id]) Object.assign(r, { name: sys[r.id].name, description: sys[r.id].description })
      // Saved before the storage setting appeared, so we add it
      if (saved.data?.backups && !saved.data.backups.storage) {
        saved.data.backups.storage = storageSeed()
        delete saved.data.backups.target
      }
      if (saved.data?.retention) saved.data.retention.traces ??= 7 // saved before traces appeared
      // Demo data saved in another language goes to the current one; what people wrote themselves is left alone
      const oncall = saved.roles?.find((r) => r.id === 'oncall')
      if (oncall) {
        oncall.name = relocalize(oncall.name, 'settings.demo.oncallName')
        oncall.description = relocalize(oncall.description, 'settings.demo.oncallDescription')
      }
      const TOKENS = { at2: 'settings.demo.tokenGrafana', at3: 'settings.demo.tokenCi' }
      for (const tk of saved.apiTokens ?? []) if (TOKENS[tk.id]) tk.name = relocalize(tk.name, TOKENS[tk.id])
      for (const b of saved.data?.backups?.history ?? []) {
        if (b.error && relocalize(b.error, 'settings.demo.backupRetried') !== b.error) b.error = 'settings.demo.backupRetried'
      }
      return relocalizeNames(saved)
    }
  } catch {
    /* start from the initial settings */
  }
  return seeds()
}
const state = reactive(load())
const savedAt = ref(null)
watch(
  () => state,
  (s) => {
    try {
      window.localStorage.setItem(KEY, JSON.stringify(s))
      savedAt.value = Date.now()
    } catch {
      /* not saved: lasts until reload */
    }
  },
  { deep: true },
)

let seq = 0
const uid = (p) => `${p}${Date.now().toString(36)}${(++seq).toString(36)}`
// Who is acting is set by useAuth after sign-in
let actor = () => ME.name
export const setActor = (fn) => (actor = fn)
// action — a translation key (settings.audit.*) or ready text; params — substitutions for the key
const log = (action, target = '', params) => {
  state.audit.unshift({ id: uid('a'), at: Date.now(), by: actor(), action, target, ...(params ? { params } : {}) })
  state.audit.splice(50)
}
const randomSecret = (prefix, n = 32) => {
  const abc = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789'
  const rnd = seeded(`${prefix}${Date.now()}${Math.random()}`)
  return prefix + Array.from({ length: n }, () => abc[Math.floor(rnd() * abc.length)]).join('')
}

/** Text saved as a translation key (audit log, check errors) is shown in the current language; plain text as is */
export const tr = (v, params) => (typeof v === 'string' && v.startsWith('settings.') && te(v) ? t(v, params ?? {}) : v)

export function useSettings() {
  const roleById = (id) => state.roles.find((r) => r.id === id) ?? null
  const owners = computed(() => state.users.filter((u) => u.role === 'owner' && u.status === 'active'))

  return {
    state,
    savedAt,
    log,
    roleById,
    roleName: (id) => roleById(id)?.name ?? id,

    // ——— Users ———
    invite({ email, role }) {
      const e = email.trim().toLowerCase()
      if (state.users.some((u) => u.email === e)) return false
      // An address from the SSO domain: the person will sign in through SSO
      const sso = state.sso.enabled && state.sso.domains.includes(e.split('@')[1])
      state.users.push(
        user(e.split('@')[0], e, role, { status: 'invited', auth: sso ? 'sso' : 'password', mfa: false, lastMin: null, invitedAt: Date.now(), invitedBy: ME.name }),
      )
      log('settings.audit.inviteUser', e)
      return true
    },
    resend(u) {
      u.invitedAt = Date.now()
      log('settings.audit.resendInvite', u.email)
    },
    setRole(u, role) {
      if (u.role === role) return
      log('settings.audit.setRole', u.email, { role: roleById(role)?.name })
      u.role = role
    },
    setStatus(u, status) {
      u.status = status
      u.disabledAt = status === 'disabled' ? Date.now() : undefined
      log(status === 'disabled' ? 'settings.audit.disableUser' : 'settings.audit.enableUser', u.email)
    },
    removeUser(u) {
      const i = state.users.indexOf(u)
      if (i >= 0) state.users.splice(i, 1)
      log('settings.audit.removeUser', u.email)
    },
    resetMfa(u) {
      u.mfa = false
      log('settings.audit.resetMfa', u.email)
    },
    /** The last active owner is left alone, otherwise no one can manage the organization */
    isLastOwner: (u) => u.role === 'owner' && owners.value.length === 1 && owners.value[0] === u,

    // ——— Roles ———
    createRole({ name, from }) {
      const base = roleById(from) ?? roleById('viewer')
      const role = { id: uid('role'), name: name.trim(), system: false, description: '', perms: { ...base.perms } }
      state.roles.push(role)
      log('settings.audit.createRole', role.name)
      return role
    },
    setPerm(role, resource, level) {
      if (role.system) return
      role.perms[resource] = level
    },
    removeRole(role) {
      if (role.system) return
      for (const u of state.users) if (u.role === role.id) u.role = 'viewer'
      for (const m of state.sso.mappings) if (m.role === role.id) m.role = 'viewer'
      state.roles.splice(state.roles.indexOf(role), 1)
      log('settings.audit.removeRole', role.name)
    },
    usersWithRole: (id) => state.users.filter((u) => u.role === id).length,

    // ——— SSO ———
    setSsoSecret(secret) {
      state.sso.oidc.secret = { last4: secret.slice(-4), setAt: Date.now() }
      log('settings.audit.ssoSecret')
    },
    /** Connection check: in the demo, by whether the fields are filled in */
    testSso() {
      const o = state.sso.oidc
      const s = state.sso.saml
      let error = null
      if (state.sso.protocol === 'oidc') {
        if (!/^https:\/\//.test(o.issuer)) error = 'settings.sso.errIssuer'
        else if (!o.clientId) error = 'settings.sso.errClientId'
        else if (!o.secret) error = 'settings.sso.errSecret'
      } else if (!/^https:\/\//.test(s.metadataUrl)) error = 'settings.sso.errMetadata'
      state.sso.lastTest = { ok: !error, error, at: Date.now(), by: ME.name }
      return !error
    },
    addMapping() {
      state.sso.mappings.push({ id: uid('m'), group: '', role: 'viewer' })
    },
    removeMapping(m) {
      state.sso.mappings.splice(state.sso.mappings.indexOf(m), 1)
    },

    // ——— Kazami AI ———
    setKey(providerId, key, baseUrl = '') {
      const slot = state.ai.providers[providerId]
      const last4 = key.trim().slice(-4) || slot.key?.last4 || null
      Object.assign(slot, { key: { last4, addedAt: Date.now(), by: ME.name }, status: 'ok', checkedAt: Date.now(), baseUrl })
      log('settings.audit.addLlmKey', providerById(providerId).name)
    },
    removeKey(providerId) {
      const slot = state.ai.providers[providerId]
      slot.key = null
      slot.status = null
      log('settings.audit.removeLlmKey', providerById(providerId).name)
      // This provider's models are no longer available: switch to the first connected one
      for (const k of ['model', 'fastModel']) {
        if (state.ai[k]?.provider !== providerId) continue
        state.ai[k] = null
      }
    },
    setModel(kind, provider, id) {
      state.ai[kind] = { provider, id }
      log(kind === 'model' ? 'settings.audit.setModel' : 'settings.audit.setFastModel', id)
    },

    // ——— API tokens ———
    createToken({ name, scope, days }) {
      const secret = randomSecret('kz_api_')
      const token = {
        id: uid('at'),
        name: name.trim(),
        scope,
        prefix: secret.slice(0, 11),
        createdBy: ME.name,
        createdAt: Date.now(),
        expiresAt: days ? Date.now() + days * DAY : null,
        lastUsedMin: null,
      }
      state.apiTokens.unshift(token)
      log('settings.audit.createToken', token.name)
      return { token, secret }
    },
    revokeToken(tok) {
      state.apiTokens.splice(state.apiTokens.indexOf(tok), 1)
      log('settings.audit.revokeToken', tok.name)
    },

    // ——— Mail ———
    setMailPassword(password) {
      state.mail.password = password ? { last4: password.slice(-4), setAt: Date.now() } : null
      log('settings.audit.mailPassword')
    },
    /** Test email: in the demo, by whether the fields are filled in */
    testMail(to) {
      const m = state.mail
      const error = !m.host ? 'smtp.hostErr' : !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(m.from) ? 'smtp.fromErr' : m.user && !m.password ? 'smtp.passwordErr' : null
      m.lastTest = { ok: !error, error, at: Date.now(), by: actor(), to }
      return !error
    },

    // ——— Backups ———
    backupNow() {
      const b = state.data.backups
      const item = { id: uid('b'), at: Date.now(), sizeGb: null, ok: null, running: true }
      b.history.unshift(item)
      log('settings.audit.backupNow')
      setTimeout(() => {
        const live = b.history.find((x) => x.id === item.id)
        if (!live) return
        // A storage with errors in its settings: the backup will not get there
        const errors = Object.values(validateStorage(b.storage, '', !!b.storage[b.storage.provider].secret))
        if (errors.length) Object.assign(live, { running: false, ok: false, error: t('settings.data.storageError', { error: errors[0] }) })
        else Object.assign(live, { running: false, ok: true, sizeGb: 12.4 })
        b.history.splice(10)
      }, 2600)
    },

    // ——— Backup storage ———
    setStorageSecret(provider, secret) {
      const c = state.data.backups.storage[provider]
      c.secret = { last4: secret.trim().slice(-4), setAt: Date.now() }
      log('settings.audit.storageSecret', provider)
    },
    removeStorageSecret(provider) {
      state.data.backups.storage[provider].secret = null
    },
    setStorageTest(result) {
      state.data.backups.storage.lastTest = { ...result, at: Date.now(), by: actor() }
      log(result.ok ? 'settings.audit.storageTested' : 'settings.audit.storageFailed', state.data.backups.storage.provider)
    },

    resetToSeeds() {
      Object.assign(state, seeds())
    },
  }
}
