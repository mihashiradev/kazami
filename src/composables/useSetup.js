import { computed, nextTick, reactive, ref, watch } from 'vue'
import { setupBackend } from '@backend/setup'
import { INSTANCE } from '@/data/instance'
import { keyError } from '@/data/llm'
import { secretError, storageSeed, validate as validateStorage } from '@/data/s3'
import { isSlug, slugify } from '@/lib/slug'
import { localTz } from '@/lib/timezones'
import { t } from '@/i18n'

// The first setup wizard: a draft of all settings, checks by step and applying.
// The draft lives in sessionStorage (it survives a language change, which reloads the page),
// secrets only in memory: they never get into browser storage.

export const STEPS = ['welcome', 'org', 'owner', 'signin', 'mail', 'data', 'ai', 'finish']
export const PASSWORD_MIN = 12

const DRAFT_KEY = 'kazami:setup:draft'
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const HOST = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$/i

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
    org: { name: '', slug: '', slugEdited: false, timezone: localTz, timeFormat: '24' },
    owner: { name: '', email: '' },
    signin: { sso: false, provider: 'keycloak', issuer: '', clientId: 'kazami', domains: [], jit: true, defaultRole: 'viewer', test: null },
    mail: { enabled: true, host: '', port: 587, security: 'starttls', user: '', from: '', test: null },
    data: { retention: { metrics: 30, logs: 14 }, starters: true, backups: false, storage: freshStorage(), test: null },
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
// Errors returned by the hub: { step: { field: text } }. They live until the first edit
const refused = reactive({})
const FIELD = { clientSecret: 'secret' } // fields that are named differently in the form
const ownerName = ref('')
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

watch(
  () => [draft.org, draft.owner, draft.signin, draft.mail, draft.data, draft.ai, secrets],
  () => Object.keys(refused).forEach((k) => delete refused[k]),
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
    if (!isSlug(d.org.slug)) e.slug = t('setup.org.slugErr')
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
    const err = keyError(d.ai.provider, secrets.aiKey)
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
  const err = (field) => refused[step.value]?.[field] ?? (shown[step.value] ? errors.value[field] ?? '' : '')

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

  // ——— Connection checks ———
  /** Check a step's settings: the fields first, then the service itself */
  async function test() {
    const section = step.value
    shown[section] = true
    const wrong = Object.values(errors.value)[0]
    if (wrong) return (draft[section].test = { state: 'fail', error: wrong })
    draft[section].test = { state: 'running' }
    try {
      const error = await setupBackend.check(section, draft, secrets)
      draft[section].test = error ? { state: 'fail', error } : { state: 'ok', at: Date.now() }
    } catch (e) {
      draft[section].test = { state: 'fail', error: e.text ?? String(e) }
      if (e.code === 'setup_token') askCodeAgain(e)
    }
  }

  // ——— Setup code ———
  /** The code from the hub log: 8 letters and digits, a hyphen in the middle */
  function formatCode(v) {
    const raw = v.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 8)
    return raw.length > 4 ? `${raw.slice(0, 4)}-${raw.slice(4)}` : raw
  }
  async function verifyCode() {
    shown.welcome = true
    if (secrets.code.replace('-', '').length !== 8) return false
    try {
      await setupBackend.verify(secrets.code)
      draft.verified = true
      return true
    } catch (e) {
      refused.welcome = { code: e.text ?? String(e) }
      return false
    }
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

  const failure = ref('')
  const doneTasks = reactive(new Set())
  /** The hub applies the settings and signs in as the owner. false — it did not work, the reason is in failure */
  async function apply() {
    failure.value = ''
    doneTasks.clear()
    try {
      ownerName.value = await setupBackend.apply(draft, secrets, (id) => doneTasks.add(id))
      return true
    } catch (e) {
      showFailure(e)
      return false
    }
  }
  function showFailure(e) {
    if (e.code === 'setup_token') return askCodeAgain(e)
    for (const [field, text] of Object.entries(e.fields ?? {})) {
      const [s, name] = field.split('.')
      ;(refused[s] ??= {})[FIELD[name] ?? name] = text
    }
    // The hub did not accept a field: go back to its step
    const bad = STEPS.findIndex((s) => refused[s])
    if (bad >= 0) (draft.step = bad), (shown[STEPS[bad]] = true)
    else failure.value = e.text ?? String(e)
  }
  // The code is confirmed for an hour: if the wizard was closed for long, it is needed again
  async function askCodeAgain(e) {
    draft.verified = false
    draft.step = 0
    secrets.code = ''
    shown.welcome = true
    await nextTick() // editing the fields above clears old errors
    refused.welcome = { code: e.text }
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

  return { draft, secrets, step, errors, err, go, next, skip, setName, formatCode, verifyCode, test, tasks, doneTasks, failure, apply, ownerName, clear }
}
