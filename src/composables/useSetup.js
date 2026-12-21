import { computed, reactive, watch } from 'vue'
import { useSettings } from '@/composables/useSettings'
import { useOrganizations } from '@/composables/useOrganizations'
import { useAuth } from '@/composables/useAuth'
import { INSTANCE, markConfigured } from '@/data/instance'
import { MODELS, providerById } from '@/data/llm'
import { secretError, storageSeed, validate as validateStorage } from '@/data/s3'
import { TIMEZONES } from '@/lib/timezones'
import { t } from '@/i18n'

// The first setup wizard: a draft of all settings, checks by step and applying.
// The draft lives in sessionStorage (it survives a language change, which reloads the page),
// secrets only in memory: they never get into browser storage.

export const STEPS = ['welcome', 'org', 'owner', 'signin', 'mail', 'data', 'ai', 'finish']
export const PASSWORD_MIN = 12

const DRAFT_KEY = 'kazami:setup:draft'
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const HOST = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$/i

const guessTz = () => {
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
  return TIMEZONES.includes(tz) ? tz : 'UTC'
}

// Backup storage for a new installation: the structure is as in the settings, but without demo keys
function freshStorage() {
  const s = storageSeed()
  s.provider = 'aws'
  Object.assign(s.aws, { bucket: 'kazami-backups', accessKeyId: '', secret: null, auth: 'keys' })
  Object.assign(s.r2, { bucket: 'kazami-backups' })
  Object.assign(s.s3, { bucket: 'kazami-backups' })
  s.lastTest = null
  return s
}

function fresh() {
  return {
    step: 0,
    reached: 0,
    verified: false,
    org: { name: '', slug: '', slugEdited: false, timezone: guessTz(), timeFormat: '24' },
    owner: { name: '', email: '' },
    signin: { sso: false, provider: 'keycloak', issuer: '', clientId: 'kazami', domains: [], jit: true, defaultRole: 'viewer', test: null },
    mail: { enabled: true, host: '', port: 587, security: 'starttls', user: '', from: '', test: null },
    data: { retention: { metrics: 30, logs: 14 }, backups: false, storage: freshStorage(), test: null },
    ai: { enabled: false, provider: 'anthropic', baseUrl: '', model: 'claude-sonnet-5-5', test: null },
  }
}

function load() {
  try {
    const saved = JSON.parse(sessionStorage.getItem(DRAFT_KEY))
    if (saved?.org) return { ...fresh(), ...saved }
  } catch {
    /* start over */
  }
  return fresh()
}

const draft = reactive(load())
// Secrets only in memory
const secrets = reactive({ code: '', password: '', password2: '', ssoSecret: '', smtpPassword: '', s3Secret: '', aiKey: '' })
// On which steps "Next" has already been pressed: from then on errors are shown
const shown = reactive({})

watch(
  draft,
  (v) => {
    try {
      sessionStorage.setItem(DRAFT_KEY, JSON.stringify(v))
    } catch {
      /* without storage, until a reload */
    }
  },
  { deep: true },
)

// If the fields were changed after the check, the result is stale
watch(
  () => [draft.signin.issuer, draft.signin.clientId, draft.signin.provider, secrets.ssoSecret],
  () => draft.signin.test?.state !== 'running' && (draft.signin.test = null),
)
watch(
  () => [draft.mail.host, draft.mail.port, draft.mail.security, draft.mail.user, draft.mail.from, secrets.smtpPassword],
  () => draft.mail.test?.state !== 'running' && (draft.mail.test = null),
)
watch(
  () => [JSON.stringify(draft.data.storage), secrets.s3Secret],
  () => draft.data.test?.state !== 'running' && (draft.data.test = null),
)
watch(
  () => [draft.ai.provider, draft.ai.baseUrl, secrets.aiKey],
  () => draft.ai.test?.state !== 'running' && (draft.ai.test = null),
)

// A short name from the name: Latin letters, digits and hyphens
const TRANSLIT = { а: 'a', б: 'b', в: 'v', г: 'g', ґ: 'g', д: 'd', е: 'e', ё: 'e', є: 'ye', ж: 'zh', з: 'z', и: 'i', і: 'i', ї: 'yi', й: 'y', к: 'k', л: 'l', м: 'm', н: 'n', о: 'o', п: 'p', р: 'r', с: 's', т: 't', у: 'u', ф: 'f', х: 'h', ц: 'ts', ч: 'ch', ш: 'sh', щ: 'sch', ъ: '', ы: 'y', ь: '', э: 'e', ю: 'yu', я: 'ya' }
export const slugify = (s) =>
  s
    .toLowerCase()
    .split('')
    .map((ch) => TRANSLIT[ch] ?? ch)
    .join('')
    .normalize('NFKD')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 40)
    .replace(/-+$/, '')

/** Password strength 0…4: length, variety of characters */
export function strength(p) {
  if (!p) return 0
  let score = 0
  if (p.length >= PASSWORD_MIN) score++
  if (p.length >= 16) score++
  const kinds = [/[a-z]/, /[A-Z]/, /\d/, /[^A-Za-z0-9]/].filter((r) => r.test(p)).length
  if (kinds >= 3) score++
  if (kinds === 4 || p.length >= 24) score++
  return p.length < 8 ? Math.min(score, 1) : Math.max(1, score)
}

export const ssoRedirect = () => `${INSTANCE.publicUrl.replace(/\/$/, '')}/auth/oidc/callback`

// ——— Errors by step: { field: text } ———
function errorsOf(step) {
  const e = {}
  const d = draft
  if (step === 'welcome') {
    if (!d.verified) e.code = t('setup.welcome.codeRequired')
  } else if (step === 'org') {
    const n = d.org.name.trim()
    if (n.length < 2 || n.length > 60) e.name = t('setup.org.nameErr')
    if (!/^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])$/.test(d.org.slug)) e.slug = t('setup.org.slugErr')
  } else if (step === 'owner') {
    if (!d.owner.name.trim()) e.name = t('setup.owner.nameErr')
    if (!EMAIL.test(d.owner.email.trim())) e.email = t('setup.owner.emailErr')
    if (secrets.password.length < PASSWORD_MIN) e.password = t('setup.owner.passwordErr', { n: PASSWORD_MIN })
    else if (secrets.password2 !== secrets.password) e.password2 = t('setup.owner.password2Err')
  } else if (step === 'signin' && d.signin.sso) {
    if (!/^https:\/\/[^\s/]+/.test(d.signin.issuer.trim())) e.issuer = t('setup.signin.issuerErr')
    if (!d.signin.clientId.trim()) e.clientId = t('setup.signin.clientIdErr')
    if (secrets.ssoSecret.trim().length < 8) e.secret = t('setup.signin.secretErr')
  } else if (step === 'mail' && d.mail.enabled) {
    if (!HOST.test(d.mail.host.trim())) e.host = t('smtp.hostErr')
    const port = Number(d.mail.port)
    if (!Number.isInteger(port) || port < 1 || port > 65535) e.port = t('smtp.portErr')
    if (!EMAIL.test(d.mail.from.trim())) e.from = t('smtp.fromErr')
    if (d.mail.user.trim() && !secrets.smtpPassword) e.password = t('smtp.passwordErr')
  } else if (step === 'data' && d.data.backups) {
    Object.assign(e, storageErrors())
  } else if (step === 'ai' && d.ai.enabled) {
    const err = useSettings().keyError(d.ai.provider, secrets.aiKey)
    if (err) e.key = err
    if (d.ai.provider === 'local' && !/^https?:\/\/\S+/.test(d.ai.baseUrl.trim())) e.baseUrl = t('setup.ai.baseUrlErr')
  }
  return e
}

// Storage checks are the same as in the settings; the secret is checked against the provider's format
function storageErrors() {
  const s = draft.data.storage
  const typed = secrets.s3Secret.trim()
  const withSecret = { ...s, [s.provider]: { ...s[s.provider], secret: typed ? { last4: typed.slice(-4) } : null } }
  const e = validateStorage(withSecret)
  if (typed) {
    const se = secretError(s.provider, typed)
    if (se) e.secret = se
  }
  return e
}

// The first step with errors (-1 — all filled in). You cannot go past it
const firstBad = () => STEPS.findIndex((s) => Object.keys(errorsOf(s)).length)

// After a reload there are no secrets in memory: go back to the step where they must be entered again
let clamped = false
function clampToValid() {
  if (clamped) return
  clamped = true
  const bad = firstBad()
  if (bad >= 0 && bad < draft.reached) {
    draft.reached = bad
    draft.step = Math.min(draft.step, bad)
  }
}

export function useSetup() {
  clampToValid()
  const step = computed(() => STEPS[draft.step])
  const errors = computed(() => errorsOf(step.value))
  const err = (field) => (shown[step.value] ? errors.value[field] ?? '' : '')

  function go(i) {
    if (i < 0 || i >= STEPS.length || i > draft.reached) return
    const bad = firstBad()
    if (bad >= 0 && i > bad) return
    draft.step = i
  }
  /** "Next": if the step has errors, show them and stay */
  function next() {
    shown[step.value] = true
    if (Object.keys(errors.value).length) return false
    draft.step++
    draft.reached = Math.max(draft.reached, draft.step)
    return true
  }
  /** Skip an optional step: turn it off and move on */
  function skip() {
    const s = step.value
    if (s === 'signin') draft.signin.sso = false
    if (s === 'mail') draft.mail.enabled = false
    if (s === 'data') draft.data.backups = false
    if (s === 'ai') draft.ai.enabled = false
    shown[s] = false
    return next()
  }

  // The slug follows the name until it is edited by hand
  function setName(v) {
    draft.org.name = v
    if (!draft.org.slugEdited) draft.org.slug = slugify(v)
  }

  // ——— Connection checks (in the demo, by whether the fields are filled in, with a delay) ———
  const wait = (ms) => new Promise((r) => setTimeout(r, ms))
  async function runTest(section, ms, check) {
    shown[step.value] = true
    draft[section].test = { state: 'running' }
    await wait(ms)
    const error = check()
    draft[section].test = error ? { state: 'fail', error } : { state: 'ok', at: Date.now() }
  }
  const firstError = () => Object.values(errorsOf(step.value))[0] ?? null
  const testSso = () => runTest('signin', 1300, firstError)
  const testMail = () => runTest('mail', 1500, firstError)
  const testStorage = () => runTest('data', 1400, firstError)
  const testAi = () => runTest('ai', 1200, firstError)

  // ——— Setup code ———
  /** The code from the hub log: 8 letters and digits, a hyphen in the middle. In the demo any such code works */
  function formatCode(v) {
    const raw = v.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 8)
    return raw.length > 4 ? `${raw.slice(0, 4)}-${raw.slice(4)}` : raw
  }
  async function verifyCode() {
    shown.welcome = true
    if (secrets.code.replace('-', '').length !== 8) return false
    await wait(700)
    draft.verified = true
    return true
  }

  // ——— Applying ———
  /** Tasks the hub will run, in order of execution */
  const tasks = computed(() =>
    [
      { id: 'encrypt', on: true },
      { id: 'org', on: true },
      { id: 'owner', on: true },
      { id: 'signin', on: true },
      { id: 'mail', on: draft.mail.enabled },
      { id: 'data', on: true },
      { id: 'ai', on: draft.ai.enabled },
    ].filter((x) => x.on),
  )

  function apply() {
    const st = useSettings()
    const s = st.state
    const d = draft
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
    markConfigured()

    // Sign in as the owner
    const auth = useAuth()
    auth.start(owner, { method: 'password', remember: true })
    return owner
  }

  /** After a successful launch the draft is no longer needed */
  function clear() {
    Object.assign(draft, fresh())
    Object.keys(secrets).forEach((k) => (secrets[k] = ''))
    Object.keys(shown).forEach((k) => delete shown[k])
    try {
      sessionStorage.removeItem(DRAFT_KEY)
    } catch {
      /* nothing */
    }
  }

  const providerName = computed(() => providerById(draft.ai.provider)?.name)

  return { draft, secrets, step, errors, err, go, next, skip, setName, formatCode, verifyCode, testSso, testMail, testStorage, testAi, tasks, apply, clear, providerName }
}
