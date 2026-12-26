import { useSettings } from '@/composables/useSettings'
import { useOrganizations } from '@/composables/useOrganizations'
import { startSession } from './auth'
import { INSTANCE } from './instance'
import { t } from '@/i18n'

// First setup wizard in the demo: the result goes into the demo organization
const wait = (ms) => new Promise((r) => setTimeout(r, ms))

export const setupBackend = {
  async environment() {
    return { url: { ok: true, text: t('setup.welcome.envUrlOk') }, version: { ok: true, text: t('setup.welcome.envVersionOk') } }
  },
  verify: () => wait(700), // any code of 8 letters and digits is accepted
  async apply(draft, secrets, onTask) {
    for (const id of ['org', 'owner', 'data', 'agent']) {
      await wait(420 + Math.random() * 260)
      onTask(id)
    }
    await wait(450)
    return applyToDemo(draft)
  },
}

async function applyToDemo(d) {
  const st = useSettings()
  const s = st.state

  // Organization; the public address comes from the environment
  Object.assign(s.org, { name: d.org.name.trim(), slug: d.org.slug, timezone: d.org.timezone, timeFormat: d.org.timeFormat, publicUrl: INSTANCE.publicUrl })
  const orgs = useOrganizations()
  if (orgs.current.value) orgs.current.value.name = s.org.name

  // Owner: a new user, or a promotion of an existing one with the same email
  const email = d.owner.email.trim().toLowerCase()
  let owner = s.users.find((u) => u.email === email)
  if (owner) Object.assign(owner, { name: d.owner.name.trim(), role: 'owner', status: 'active', auth: 'password' })
  else {
    owner = { id: email, name: d.owner.name.trim(), email, role: 'owner', status: 'active', auth: 'password', mfa: false, lastMin: 0, createdAt: Date.now() }
    s.users.unshift(owner)
  }
  if (!s.org.supportEmail) s.org.supportEmail = email

  // Everything else is off on a new hub: the list on "Overview" reminds about this
  s.security.passwordLogin = true
  for (const part of [s.sso, s.mail, s.ai, s.data.backups]) part.enabled = false

  s.data.traces = d.traces
  s.data.checks = d.checks
  s.data.clusters = d.clusters

  st.log('settings.audit.setupDone')
  startSession(owner, { method: 'password', remember: true })
  return owner.name
}
