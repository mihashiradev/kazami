// @ts-check
import { computed, onScopeDispose, reactive, ref, shallowRef } from 'vue'
import { api } from '../client'
import { savedAt, useAutosave } from './autosave'
import { useAuth } from './auth'
import { emptyStorage } from '@/data/s3'
import { useDraft } from '@/composables/useDraft'

// Backups of the whole hub. They are managed by the owners of the first organization (hubOwner)
const POLL_MS = 2000
const PLAN = ['enabled', 'schedule', 'time', 'keep', 'contents', 'traces']
const ms = (iso) => (iso ? Date.parse(iso) : null)

const itemOf = (b) => ({ ...b, at: ms(b.startedAt) })

/** Hub response → form: fields belong to their provider, the rest stay empty */
function formOf(storage) {
  const form = emptyStorage()
  if (!storage.bucket) return form
  const { provider, secret: _, ...fields } = storage
  form.provider = provider
  for (const k of Object.keys(form[provider])) if (fields[k] !== undefined) form[provider][k] = fields[k]
  if (provider === 's3' && !form.s3.sse) form.s3.sse = 'none'
  return form
}
const bodyOf = ({ secret, ...form }) => ({ provider: form.provider, ...form[form.provider], ...(secret.trim() && { secret: secret.trim() }) })

export function useBackups() {
  const { hubOwner } = useAuth()
  const plan = reactive({ enabled: false, schedule: 'daily', time: '03:00', keep: 14, contents: 'all', traces: false })
  const storage = useDraft({ ...emptyStorage(), secret: '' })
  const info = reactive({ timezone: 'UTC', nextAt: /** @type {number | null} */ (null), configured: false, provider: '', secret: /** @type {any} */ (null), lastTest: /** @type {any} */ (null) })
  const history = shallowRef(/** @type {ReturnType<typeof itemOf>[]} */ ([]))
  const lost = ref('') // the history was not updated
  let version = 0

  function show(s, { form = true } = {}) {
    version = s.version
    Object.assign(info, {
      timezone: s.timezone,
      nextAt: ms(s.nextAt),
      configured: !!s.storage.bucket,
      provider: s.storage.bucket ? s.storage.provider : '',
      secret: s.storage.secret.setAt ? { last4: s.storage.secret.last4, setAt: ms(s.storage.secret.setAt) } : null,
      lastTest: s.lastTest && { ...s.lastTest, at: ms(s.lastTest.at) },
    })
    if (form) storage.reset({ ...formOf(s.storage), secret: '' })
  }
  const patch = (body) =>
    api('patch', '/instance/backups/settings', { body, version }).catch(async (e) => {
      if (e.code === 'version_mismatch') await load() // someone else changed the settings — show their version
      throw e
    })

  const saver = useAutosave(plan, async (body) => show(await patch(body), { form: false }), {
    valid: (k, v) => k !== 'time' || /^([01]\d|2[0-3]):[0-5]\d$/.test(v),
    undo: ['enabled'],
  })

  let timer
  async function loadHistory() {
    clearTimeout(timer)
    try {
      history.value = (await api('get', '/instance/backups')).items.map(itemOf)
      lost.value = ''
    } catch (e) {
      lost.value = e.text ?? String(e)
    }
    if (history.value.some((b) => b.state === 'running')) timer = setTimeout(loadHistory, POLL_MS)
  }
  onScopeDispose(() => clearTimeout(timer))

  async function load() {
    if (!hubOwner.value) return
    const [s] = await Promise.all([api('get', '/instance/backups/settings'), loadHistory()])
    show(s)
    saver.reset(Object.fromEntries(PLAN.map((k) => [k, s[k]])))
  }

  return {
    hubOwner,
    plan,
    planError: computed(() => saver.error.value || lost.value),
    info,
    storage,
    history,
    load,
    async saveStorage() {
      show(await patch({ storage: bodyOf(storage.form) }))
      savedAt.value = Date.now()
    },
    /** A check of what is in the form now: { ok, steps: [{ id, ok, ms }], error } */
    async testStorage() {
      const res = await api('post', '/instance/backups/test', { body: bodyOf(storage.form) })
      if (!storage.dirty.value) show(await api('get', '/instance/backups/settings'), { form: false })
      return res
    },
    async start() {
      const b = await api('post', '/instance/backups')
      history.value = [itemOf(b), ...history.value]
      timer = setTimeout(loadHistory, POLL_MS)
    },
  }
}
