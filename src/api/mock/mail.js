import { computed, reactive } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { useDraft } from '@/composables/useDraft'
import { useSettings } from '@/composables/useSettings'
import { sleep } from '@/lib/time'
import { t } from '@/i18n'

// The same as in hub/mail.js, on demo data
const st = useSettings()
const KEYS = ['enabled', 'host', 'port', 'security', 'user', 'from']

const problems = (m, last4) => ({
  ...(!/^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$/i.test(m.host) && { host: t('smtp.hostErr') }),
  ...(!(Number.isInteger(Number(m.port)) && m.port > 0 && m.port < 65536) && { port: t('smtp.portErr') }),
  ...(m.user && !m.password && last4 === null && { password: t('smtp.passwordErr') }),
  ...(!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(m.from) && { from: t('smtp.fromErr') }),
})

export function useMail() {
  const mail = st.state.mail
  const values = () => ({ ...Object.fromEntries(KEYS.map((k) => [k, mail[k]])), password: '' })
  const draft = useDraft(values())
  const info = reactive({
    version: 1,
    last4: computed(() => mail.password?.last4 ?? null),
    lastTest: computed(() => mail.lastTest && { ...mail.lastTest, error: mail.lastTest.error ? t(mail.lastTest.error) : '' }),
  })
  return {
    ...draft,
    info,
    load: async () => {},
    to: computed(() => useAuth().user.value?.email ?? st.state.org.supportEmail),
    canRead: computed(() => true),
    canEdit: computed(() => true),
    async save() {
      const { password, ...rest } = draft.form
      const fields = rest.enabled ? problems(draft.form, info.last4) : {}
      if (Object.keys(fields).length) throw Object.assign(new Error(), { fields, text: Object.values(fields)[0] })
      Object.assign(mail, rest, { lastTest: null })
      if (password) st.setMailPassword(password)
      draft.reset(values())
      info.version++
    },
    async test() {
      await sleep(1200)
      st.testMail(useAuth().user.value?.email ?? st.state.org.supportEmail)
    },
  }
}
