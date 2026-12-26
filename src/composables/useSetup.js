import { computed, nextTick, reactive, ref, watch } from 'vue'
import { setupBackend } from '@backend/setup'
import { INSTANCE } from '@/data/instance'
import { isSlug, slugify } from '@/lib/slug'
import { localTz } from '@/lib/timezones'
import { t } from '@/i18n'

// The first setup wizard: only what the hub cannot start without. The rest is in the settings,
// the to-do list is on the "Overview".
// The draft lives in sessionStorage (it survives a language change, which reloads the page),
// secrets only in memory: they never get into browser storage.

export const STEPS = ['welcome', 'org', 'features', 'owner', 'finish']
export const PASSWORD_MIN = 12

const DRAFT_KEY = 'kazami:setup:draft'
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

function fresh() {
  return {
    step: 0,
    reached: 0,
    verified: false,
    org: { name: '', slug: '', slugEdited: false, timezone: localTz, timeFormat: '24' },
    owner: { name: '', email: '' },
    traces: true,
    checks: true,
    clusters: false, // needed only if they exist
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
const secrets = reactive({ code: '', password: '', password2: '' })
// Errors returned by the hub: { step: { field: text } }. They live until the first edit
const refused = reactive({})
const ownerName = ref('')
const verifying = ref(false)
/** The agent next to the hub is already sending data: "Overview" waits for it rather than asking to connect a host */
export const waitingFirstHost = ref(false)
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
  () => [draft.org, draft.owner, secrets],
  () => Object.keys(refused).forEach((k) => delete refused[k]),
  { deep: true },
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
  // The slug follows the name until it is edited by hand
  function setName(v) {
    draft.org.name = v
    if (!draft.org.slugEdited) draft.org.slug = slugify(v)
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
    verifying.value = true
    try {
      await setupBackend.verify(secrets.code)
      draft.verified = true
      return true
    } catch (e) {
      refused.welcome = { code: e.text ?? String(e) }
      return false
    } finally {
      verifying.value = false
    }
  }
  /** A code from a link (/setup#XXXX-XXXX) confirms itself */
  function openWith(hash) {
    const code = formatCode(hash)
    if (draft.verified || code.length !== 9) return
    draft.step = 0
    secrets.code = code
    verifyCode()
  }

  // ——— Applying ———
  /** Tasks the hub will run, in order of execution */
  const tasks = ['org', 'owner', 'data', ...(INSTANCE.localAgent ? ['agent'] : [])]

  const failure = ref('')
  const doneTasks = reactive(new Set())
  /** The hub applies the settings and signs in as the owner. false — it did not work, the reason is in failure */
  async function apply() {
    failure.value = ''
    doneTasks.clear()
    try {
      ownerName.value = await setupBackend.apply(draft, secrets, (id) => doneTasks.add(id))
      waitingFirstHost.value = INSTANCE.localAgent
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
      ;(refused[s] ??= {})[name] = text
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

  return { draft, secrets, step, errors, err, go, next, setName, formatCode, verifying, verifyCode, openWith, tasks, doneTasks, failure, apply, ownerName, clear }
}
