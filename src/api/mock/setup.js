import { useSettings } from '@/composables/useSettings'
import { useOrganizations } from '@/composables/useOrganizations'
import { MODELS } from '@/data/llm'
import { LOCAL_MODELS } from './ai'
import { startSession } from './auth'
import { INSTANCE } from './instance'
import { t } from '@/i18n'

// First setup wizard in the demo: checks always pass, the result goes into the demo organization
const wait = (ms) => new Promise((r) => setTimeout(r, ms))

export const setupBackend = {
  async environment() {
    return { url: { ok: true, text: t('setup.welcome.envUrlOk') }, version: { ok: true, text: t('setup.welcome.envVersionOk') } }
  },
  verify: () => wait(700), // any code of 8 letters and digits is accepted
  async check(section, draft) {
    await wait(1300)
    if (section === 'ai' && draft.ai.provider === 'local') Object.assign(draft.ai, { models: LOCAL_MODELS, model: draft.ai.model || LOCAL_MODELS[0].id })
    return null
  },
  async apply(draft, secrets, onTask) {
    for (const [i, id] of ['encrypt', 'org', 'owner', 'signin', 'mail', 'data', 'ai'].entries()) {
      await wait(i === 0 ? 700 : 420 + Math.random() * 260)
      onTask(id)
    }
    await wait(450)
    return applyToDemo(draft, secrets)
  },
}

async function applyToDemo(d, secrets) {
  const st = useSettings()
  const s = st.state
  const now = Date.now()
  const last4 = (v) => ({ last4: v.trim().slice(-4), setAt: now })

  // Organization; the public address comes from the environment
  Object.assign(s.org, { name: d.org.name.trim(), slug: d.org.slug, timezone: d.org.timezone, timeFormat: d.org.timeFormat, publicUrl: INSTANCE.publicUrl })
  const orgs = useOrganizations()
  if (orgs.current.value) orgs.current.value.name = s.org.name

  // Owner: a new user, or a promotion of an existing one with the same email
  const email = d.owner.email.trim().toLowerCase()
  let owner = s.users.find((u) => u.email === email)
  if (owner) Object.assign(owner, { name: d.owner.name.trim(), role: 'owner', status: 'active', auth: 'password' })
  else {
    owner = { id: email, name: d.owner.name.trim(), email, role: 'owner', status: 'active', auth: 'password', mfa: false, lastMin: 0, createdAt: now }
    s.users.unshift(owner)
  }
  if (!s.org.supportEmail) s.org.supportEmail = email

  // Sign-in
  s.security.passwordLogin = true
  s.sso.enabled = d.signin.sso
  if (d.signin.sso) {
    Object.assign(s.sso, { protocol: 'oidc', provider: d.signin.provider, jit: d.signin.jit, defaultRole: d.signin.defaultRole, domains: [...d.signin.domains] })
    Object.assign(s.sso.oidc, { issuer: d.signin.issuer.trim(), clientId: d.signin.clientId.trim(), secret: last4(secrets.ssoSecret) })
    s.sso.lastTest = d.signin.test?.state === 'ok' ? { ok: true, at: d.signin.test.at, by: owner.name } : null
  }

  // Mail
  s.mail = {
    enabled: d.mail.enabled,
    host: d.mail.host.trim(),
    port: Number(d.mail.port),
    security: d.mail.security,
    user: d.mail.user.trim(),
    password: d.mail.user.trim() && secrets.smtpPassword ? last4(secrets.smtpPassword) : null,
    from: d.mail.from.trim(),
    lastTest: d.mail.test?.state === 'ok' ? { ok: true, at: d.mail.test.at, by: owner.name } : null,
  }

  // Data
  Object.assign(s.data.retention, d.data.retention)
  s.data.backups.enabled = d.data.backups
  if (d.data.backups) {
    const storage = JSON.parse(JSON.stringify(d.data.storage))
    storage[storage.provider].secret = last4(secrets.s3Secret)
    storage.lastTest = d.data.test?.state === 'ok' ? { ok: true, at: d.data.test.at, provider: storage.provider, fingerprint: null, ms: 92, by: owner.name } : null
    s.data.backups.storage = storage
  }

  // Kazami AI
  s.ai.enabled = d.ai.enabled
  if (d.ai.enabled) {
    const p = d.ai.provider
    const slot = s.ai.providers[p]
    slot.key = secrets.aiKey.trim() ? { last4: secrets.aiKey.trim().slice(-4), addedAt: now, by: owner.name } : { last4: null, addedAt: now, by: owner.name }
    slot.status = 'ok'
    slot.checkedAt = now
    if (p === 'local') slot.baseUrl = d.ai.baseUrl.trim()
    s.ai.model = { provider: p, id: d.ai.model }
    const fast = MODELS.find((m) => m.provider === p && m.fast)
    s.ai.fastModel = fast ? { provider: p, id: fast.id } : { provider: p, id: d.ai.model }
  }

  st.log('settings.audit.setupDone')
  startSession(owner, { method: 'password', remember: true })
  return owner.name
}
