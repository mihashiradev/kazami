// @ts-check
import { api, apiStream, ApiError } from '../client'
import { INSTANCE, markConfigured } from './instance'
import { useAuth } from './auth'
import { locale, t } from '@/i18n'

// First setup wizard on a real hub

export const setupBackend = {
  /** What is known about the environment: { url, version } → { text, ok } */
  async environment() {
    const answer = await api('get', '/setup/environment')
    // A server often cannot see itself from outside. The wizard is open at this address, so the address works
    const state = answer.publicUrl === 'unreachable' && location.origin === INSTANCE.publicUrl ? 'ok' : answer.publicUrl
    const https = INSTANCE.publicUrl.startsWith('https://')
    return {
      url: { ok: state === 'ok' && https, text: t(state === 'ok' ? (https ? 'setup.welcome.envUrlOk' : 'setup.welcome.envUrlHttp') : `setup.welcome.envUrlFail.${state}`) },
      version: { ok: true, text: '' },
    }
  },

  verify: (code) => api('post', '/setup/verify', { body: { code } }),

  /** Apply. onTask is called when the hub reports a finished step. Returns the owner's name */
  async apply(draft, secrets, onTask) {
    const { org, owner } = draft
    const body = {
      org: { name: org.name, slug: org.slug, timezone: org.timezone, timeFormat: org.timeFormat },
      owner: { name: owner.name, email: owner.email, password: secrets.password, lang: /** @type {'ru' | 'uk' | 'en'} */ (locale) },
      traces: draft.traces,
      checks: draft.checks,
      clusters: draft.clusters,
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
