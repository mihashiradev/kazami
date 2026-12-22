// @ts-check
import { api, apiStream, ApiError } from '../client'
import { INSTANCE, markConfigured } from './instance'
import { useAuth } from './auth'
import { modelView } from '@/data/llm'
import { locale, t } from '@/i18n'

// First setup wizard on a real hub

// Request bodies from the wizard draft and secrets
const sso = (d, s) => ({ provider: d.signin.provider, issuer: d.signin.issuer, clientId: d.signin.clientId, clientSecret: s.ssoSecret })
const mail = (d, s) => {
  const { host, port, security, user, from } = d.mail
  return { host, port: Number(port), security, user, password: user ? s.smtpPassword : '', from }
}
const storage = (d, s) => {
  const { provider } = d.data.storage
  const { secret, ...fields } = d.data.storage[provider]
  return { provider, ...fields, secret: s.s3Secret.trim() }
}
const ai = (d, s) => ({ provider: d.ai.provider, baseUrl: d.ai.provider === 'local' ? d.ai.baseUrl : '', model: d.ai.model, key: s.aiKey.trim() })

const CHECKS = {
  signin: (d, s) => api('post', '/setup/check/sso', { body: sso(d, s) }),
  mail: (d, s) => api('post', '/setup/check/mail', { body: { ...mail(d, s), to: d.owner.email.trim() } }),
  data: (d, s) => api('post', '/setup/check/storage', { body: storage(d, s) }),
  ai: (d, s) => api('post', '/setup/check/ai', { body: ai(d, s) }),
}

/** Models of the self-hosted server; the stronger one gets selected */
function showModels(ai, models) {
  ai.models = models
  if (!models.some((m) => m.id === ai.model)) ai.model = (models.find((m) => m.quality !== 'low') ?? models[0])?.id ?? ''
}

export const setupBackend = {
  /** What is known about the environment: { url, version } → { text, ok } */
  async environment() {
    const { publicUrl: state } = await api('get', '/setup/environment')
    const https = INSTANCE.publicUrl.startsWith('https://')
    return {
      url: { ok: state === 'ok' && https, text: t(state === 'ok' ? (https ? 'setup.welcome.envUrlOk' : 'setup.welcome.envUrlHttp') : `setup.welcome.envUrlFail.${state}`) },
      version: { ok: true, text: '' },
    }
  },

  verify: (code) => api('post', '/setup/verify', { body: { code } }),

  /** Connection check: error text or null */
  async check(section, draft, secrets) {
    const r = await CHECKS[section](draft, secrets)
    if (section === 'ai' && draft.ai.provider === 'local') showModels(draft.ai, r.models.map(modelView))
    return r.ok ? null : r.error
  },

  /** Apply. onTask is called when the hub reports a finished step. Returns the owner's name */
  async apply(draft, secrets, onTask) {
    const { org, owner, signin, data } = draft
    const body = {
      org: { name: org.name, slug: org.slug, timezone: org.timezone, timeFormat: org.timeFormat },
      owner: { name: owner.name, email: owner.email, password: secrets.password, lang: /** @type {'ru' | 'uk' | 'en'} */ (locale) },
      signin: { sso: signin.sso, ...sso(draft, secrets), domains: signin.domains, jit: signin.jit, defaultRole: signin.defaultRole },
      mail: { enabled: draft.mail.enabled, ...mail(draft, secrets) },
      data: { retention: data.retention, starters: data.starters, backups: data.backups, storage: storage(draft, secrets) },
      ai: { enabled: draft.ai.enabled, ...ai(draft, secrets) },
    }
    let done = false
    await apiStream('post', '/setup/apply', { body }, (e) => {
      if (e.type === 'task') onTask(e.task)
      if (e.type === 'done') done = true
      if (e.type === 'failed' && e.error) throw new ApiError(500, e.error)
    })
    if (!done) throw new ApiError(0, { code: 'offline', message: t('hub.offline') })
    await useAuth().reload()
    markConfigured()
    return useAuth().user.value?.name ?? owner.name
  },
}
