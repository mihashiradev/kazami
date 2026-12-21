// @ts-check
import { computed, reactive, ref } from 'vue'
import { api } from '../client'
import { savedAt, useAutosave } from './autosave'
import { useAuth } from './auth'
import { isNetwork } from '@/lib/network'
import { t } from '@/i18n'

// Organization settings: API tokens, sign-in rules and the audit log
export { savedAt }

const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const ms = (iso) => (iso ? Date.parse(iso) : null)

/** Labels for the sections of the settings menu: { section: { count, note, dot } } */
export const useSettingsNotes = () => computed(() => ({}))

/** Example API request for the "API and tokens" section */
export const apiExample = (base) => ({
  description: t('settings.api.howDescriptionNow', { url: base }),
  title: t('settings.api.exampleAudit'),
  code: `curl -H "Authorization: Bearer $KAZAMI_TOKEN" \\\n  "${base}/orgs/${org()}/audit?limit=10"`,
})

const tokenOf = (x) => ({ ...x, createdAt: ms(x.createdAt), expiresAt: ms(x.expiresAt), lastUsedAt: ms(x.lastUsedAt) })

export function useApiTokens() {
  const tokens = ref(/** @type {ReturnType<typeof tokenOf>[]} */ ([]))
  return {
    tokens,
    async load() {
      tokens.value = (await api('get', '/orgs/{org}/api-tokens', { params: { org: org() } })).items.map(tokenOf)
    },
    async create({ name, scope, days }) {
      const { token: secret, ...rest } = await api('post', '/orgs/{org}/api-tokens', { params: { org: org() }, body: { name, scope, days } })
      const token = tokenOf(rest)
      tokens.value.unshift(token)
      return { token, secret }
    },
    async revoke(token) {
      await api('delete', '/orgs/{org}/api-tokens/{id}', { params: { org: org(), id: token.id } })
      tokens.value = tokens.value.filter((x) => x.id !== token.id)
    },
  }
}

export function useSecurity() {
  const rules = reactive({ passwordLogin: true, passwordMin: 12, mfa: 'off', sessionHours: 12, idleMinutes: 60, ipAllowlist: /** @type {string[]} */ ([]), auditDays: 365 })
  const audit = ref(/** @type {any[]} */ ([]))
  let version = 0

  const saver = useAutosave(
    rules,
    async (body) => {
      const fresh = await api('patch', '/orgs/{org}/settings/security', { params: { org: org() }, body, version }).catch(async (e) => {
        if (e.code === 'version_mismatch') await load() // someone else has changed the rules: show their version
        throw e
      })
      version = fresh.version
      await Promise.all([loadAudit(), 'mfa' in body || 'passwordMin' in body ? auth.reload() : null])
    },
    {
      valid: (k, v) => (k === 'passwordMin' ? Number.isInteger(v) && v >= 8 && v <= 64 : k === 'ipAllowlist' ? v.every(isNetwork) : true),
      undo: ['passwordLogin'],
    },
  )

  async function loadAudit() {
    const { items } = await api('get', '/orgs/{org}/audit', { params: { org: org() }, query: { limit: 8 } })
    audit.value = items.map((a) => ({
      id: a.id,
      at: ms(a.at),
      by: a.actorName || t('auth.system'),
      action: t(`settings.audit.${a.action}`, a.params ?? {}),
      target: a.targetName === a.actorName ? '' : a.targetName,
    }))
  }

  async function load() {
    const [{ version: v, ...values }] = await Promise.all([api('get', '/orgs/{org}/settings/security', { params: { org: org() } }), loadAudit()])
    version = v
    saver.reset(values)
  }

  return {
    rules,
    errors: saver.errors,
    error: saver.error,
    audit,
    load,
    // There is no single sign-on yet: the hub will not let you turn off passwords and explains why
    lockout: computed(() => !rules.passwordLogin),
    withoutMfa: computed(() => 0),
  }
}
