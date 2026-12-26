// @ts-check
import { computed, reactive, ref } from 'vue'
import { api } from '../client'
import { savedAt, useAutosave } from './autosave'
import { auditOf } from './audit'
import { useAuth } from './auth'
import { loadMembers, useMembers } from './members'
import { useOrganizations } from './organizations'
import { useSources } from './sources'
import { tracesOn } from './traces'
import { bytesText } from '@/lib/format'
import { isNetwork } from '@/lib/network'
import { t } from '@/i18n'

// Organization settings: API tokens, sign-in rules and the audit log
export { savedAt }

const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const ms = (iso) => (iso ? Date.parse(iso) : null)

/** Labels for the sections of the settings menu: { section: { count, note, dot } } */
export function useSettingsNotes() {
  const { orgs } = useOrganizations()
  const { state } = useMembers()
  const { counts } = useSources()
  if (auth.allowed('users') && !state.loaded) loadMembers().catch(() => {})
  return computed(() => {
    const invited = state.users.filter((u) => u.status === 'invited').length
    return {
      orgs: { count: orgs.value.length },
      ai: { dot: auth.org.value?.ai ? 'ok' : null },
      sources: { count: counts.value.all, dot: counts.value.unknown ? 'warn' : null },
      ...(state.loaded && {
        users: { count: state.users.length, note: invited ? t('settings.nav.waiting', invited) : '' },
        roles: { count: state.roles.length },
      }),
    }
  })
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const ORG_FIELDS = ['name', 'contactEmail', 'timezone', 'weekStart', 'timeFormat', 'workloads']

export function useOrgSettings() {
  const form = reactive({ name: '', contactEmail: '', timezone: 'UTC', weekStart: 1, timeFormat: '24', workloads: 'services' })
  let version = 0
  async function load() {
    const o = await api('get', '/orgs/{org}', { params: { org: org() } })
    version = o.version
    saver.reset(Object.fromEntries(ORG_FIELDS.map((k) => [k, o[k]])))
  }
  const saver = useAutosave(
    form,
    async (body) => {
      const fresh = await api('patch', '/orgs/{org}', { params: { org: org() }, body, version }).catch(async (e) => {
        if (e.code === 'version_mismatch') await load() // someone else changed the settings — show their version
        throw e
      })
      version = fresh.version
      await Promise.all([auth.reload(), useOrganizations().load()]) // name and menu items, time zone and clock format
    },
    { valid: (k, v) => (k === 'name' ? v.trim().length > 1 : k === 'contactEmail' ? !v || EMAIL.test(v) : true) },
  )
  return { form, slug: org(), errors: saver.errors, error: saver.error, canEdit: computed(() => auth.allowed('org', 'write')), load }
}

/** Example API request for the "API and tokens" section */
export const apiExample = (base) => ({
  description: t('settings.api.howDescription', { url: base }),
  title: t('settings.api.exampleSeries'),
  code: `curl -G -H "Authorization: Bearer $KAZAMI_TOKEN" \\\n  "${base}/query" --data-urlencode 'query=topk(10, count by (__name__) ({__name__!=""}))'`,
})

/** Retention periods of the organization */
export function useRetention() {
  const days = reactive({ metrics: 30, logs: 14, traces: 7 })
  const bytes = reactive({ metrics: 0, logs: 0, traces: 0 })
  const downsample = reactive({ enabled: false, afterDays: 7, step: '5m' })
  let version = 0
  const show = (r) => {
    version = r.version
    Object.assign(bytes, { metrics: r.metricsBytes, logs: r.logsBytes, traces: r.tracesBytes })
    Object.assign(days, { metrics: r.metrics, logs: r.logs, traces: r.traces })
    Object.assign(downsample, r.downsample)
  }
  const load = async () => show(await api('get', '/orgs/{org}/settings/retention', { params: { org: org() } }))
  /** Without confirm the hub refuses to delete data: confirm_required */
  async function send(patch, confirm) {
    const body = { ...patch, ...(confirm && { confirm }) }
    show(
      await api('patch', '/orgs/{org}/settings/retention', { params: { org: org() }, body, version }).catch(async (e) => {
        if (e.code === 'version_mismatch') await load() // someone else has changed the retention periods: show their version
        throw e
      }),
    )
    savedAt.value = Date.now()
  }
  return {
    days,
    downsample,
    load,
    canEdit: computed(() => auth.allowed('org', 'write')),
    /** A trace retention period is pointless if the hub does not accept traces and no old ones are left */
    signals: computed(() => ['metrics', 'logs', ...(tracesOn.value || bytes.traces ? ['traces'] : [])]),
    hints: computed(() => ({ metrics: t('settings.data.metricsHint'), logs: t('settings.data.logsHint'), traces: t('settings.data.tracesHint') })),
    summary: computed(() => t('settings.data.used', { metrics: bytesText(bytes.metrics), logs: bytesText(bytes.logs), traces: bytesText(bytes.traces) })),
    save: (key, value, confirm) => send({ [key]: value }, confirm),
    saveDownsample: (patch, confirm) => send({ downsample: patch }, confirm),
  }
}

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
  const { state: members, needsMfa } = useMembers()
  const ssoWorks = ref(false)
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
      members.mfa = fresh.mfa
      await Promise.all([loadAudit(), 'mfa' in body || 'passwordMin' in body ? auth.reload() : null])
    },
    {
      valid: (k, v) => (k === 'passwordMin' ? Number.isInteger(v) && v >= 8 && v <= 64 : k === 'ipAllowlist' ? v.every(isNetwork) : true),
      undo: ['passwordLogin'],
    },
  )

  async function loadAudit() {
    const { items } = await api('get', '/orgs/{org}/audit', { params: { org: org() }, query: { limit: 8 } })
    audit.value = items.map(auditOf)
  }

  async function load() {
    const [{ version: v, ...values }] = await Promise.all([
      api('get', '/orgs/{org}/settings/security', { params: { org: org() } }),
      loadAudit(),
      api('get', '/orgs/{org}/settings/sso', { params: { org: org() } }).then((s) => (ssoWorks.value = s.enabled && !!s.lastTest?.ok)),
      auth.allowed('users') ? loadMembers() : null,
    ])
    version = v
    members.mfa = values.mfa
    saver.reset(values)
  }

  return {
    rules,
    errors: saver.errors,
    error: saver.error,
    audit,
    load,
    // Without a password the only way in is SSO: until it is verified, only owners can sign in
    lockout: computed(() => !rules.passwordLogin && !ssoWorks.value),
    withoutMfa: computed(() => members.users.filter((u) => u.status === 'active' && u.auth === 'password' && !u.mfa && needsMfa(u)).length),
  }
}
