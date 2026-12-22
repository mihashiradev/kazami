// @ts-check
import { computed, reactive } from 'vue'
import { api } from '../client'
import { savedAt } from './autosave'
import { useAuth } from './auth'
import { loadInstance } from './instance'
import { useDraft } from '@/composables/useDraft'

// The organization's mail server. The password goes to the hub and does not come back: only its tail is visible
const auth = useAuth()
const path = () => ({ params: { org: auth.org.value?.slug ?? '' } })

export function useMail() {
  const draft = useDraft({ enabled: false, host: '', port: 587, security: 'starttls', user: '', password: '', from: '' })
  const info = reactive({ version: 0, last4: /** @type {string | null} */ (null), lastTest: /** @type {any} */ (null) })

  function show(s) {
    const { version, password, lastTest, ...values } = s
    Object.assign(info, { version, last4: password.setAt ? password.last4 : null, lastTest })
    draft.reset({ ...values, password: '' })
  }
  const load = async () => show(await api('get', '/orgs/{org}/settings/mail', path()))

  return {
    ...draft,
    info,
    load,
    to: computed(() => auth.user.value?.email ?? ''),
    canRead: computed(() => auth.allowed('org')),
    canEdit: computed(() => auth.allowed('org', 'write')),
    async save() {
      const body = draft.changes()
      if ('port' in body) body.port = Number(body.port) || 0
      show(
        await api('patch', '/orgs/{org}/settings/mail', { ...path(), body, version: info.version }).catch(async (e) => {
          if (e.code === 'version_mismatch') await load() // someone else changed the settings — show their version
          throw e
        }),
      )
      savedAt.value = Date.now()
      await loadInstance() // the sign-in page offers a password reset only if mail works
    },
    /** An email to yourself. The result is in info.lastTest */
    async test() {
      show(await api('post', '/orgs/{org}/settings/mail/test', path()))
    },
  }
}
