import { computed, reactive } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { useDraft } from '@/composables/useDraft'
import { tr, useSettings } from '@/composables/useSettings'
import { conf, validate } from '@/data/s3'
import { sleep } from '@/lib/time'

// The same as in hub/backups.js, on demo data
const st = useSettings()
const GB = 1024 ** 3
const DAY = 86_400_000
const STEPS = ['endpoint', 'auth', 'bucket', 'write', 'read', 'delete']
const STEP_OF = { endpoint: 'endpoint', accountId: 'endpoint', region: 'endpoint', accessKeyId: 'auth', secret: 'auth', bucket: 'bucket', prefix: 'write', kmsKeyId: 'write' }

const itemOf = (h) => ({
  id: h.id,
  at: h.at,
  state: h.running ? 'running' : h.ok ? 'ok' : 'failed',
  attempt: h.retried ? 2 : 1,
  contents: h.contents ?? 'all',
  error: h.error ? tr(h.error) : '',
  bytes: (h.sizeGb ?? 0) * GB,
  uploaded: (h.sizeGb ?? 0) * GB * 0.07,
  progress: null,
})

const clone = (v) => JSON.parse(JSON.stringify(v))
function formOf({ lastTest: _, ...s }) {
  const form = clone(s)
  for (const p of ['aws', 'r2', 's3']) delete form[p].secret
  return { ...form, secret: '' }
}

export function useBackups() {
  const b = st.state.data.backups
  b.contents ??= 'all'
  b.traces ??= false
  const storage = useDraft(formOf(b.storage))
  const at = (time) => {
    const d = new Date()
    d.setHours(...time.split(':').map(Number), 0, 0)
    return d.getTime() > Date.now() ? d.getTime() : d.getTime() + DAY
  }
  const info = reactive({
    timezone: computed(() => st.state.org.timezone),
    nextAt: computed(() => (b.enabled ? at(b.time) : null)),
    configured: computed(() => !!conf(b.storage).bucket),
    provider: computed(() => b.storage.provider),
    secret: computed(() => conf(b.storage).secret),
    lastTest: computed(() => b.storage.lastTest),
  })
  return {
    hubOwner: computed(() => useAuth().user.value?.role === 'owner'),
    plan: b,
    planError: computed(() => ''),
    info,
    storage,
    history: computed(() => b.history.map(itemOf)),
    load: async () => {},
    async saveStorage() {
      const { secret, provider, ...rest } = clone(storage.form)
      for (const p of ['aws', 'r2', 's3']) Object.assign(b.storage[p], rest[p])
      b.storage.provider = provider
      b.storage.lastTest = null
      if (secret) st.setStorageSecret(provider, secret)
      storage.reset(formOf(b.storage))
    },
    async testStorage() {
      const s = storage.form
      const [field, text] = Object.entries(validate(s, s.secret, !!b.storage[s.provider].secret))[0] ?? []
      const fail = field ? STEPS.indexOf(STEP_OF[field]) : STEPS.length
      await sleep(1100)
      const ok = !field
      const steps = STEPS.slice(0, fail + 1).map((id, i) => ({ id, ok: i < fail, ms: 60 + i * 9 }))
      if (!storage.dirty.value) st.setStorageTest({ ok, ms: 84, provider: s.provider, error: text })
      return { ok, steps, error: text ?? '' }
    },
    async start() {
      st.backupNow()
    },
  }
}

