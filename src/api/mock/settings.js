import { computed, reactive, ref, toRef } from 'vue'
import DataBackups from '@/components/settings/demo/DataBackups.vue'
import DataDownsample from '@/components/settings/demo/DataDownsample.vue'
import GeneralHub from '@/components/settings/demo/GeneralHub.vue'
import GeneralMail from '@/components/settings/demo/GeneralMail.vue'
import GeneralOverview from '@/components/settings/demo/GeneralOverview.vue'
import { useAuth } from '@/composables/useAuth'
import { useOrganizations } from '@/composables/useOrganizations'
import { tr, useSettings } from '@/composables/useSettings'
import { HUB } from '@/data/mock'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// The same settings sections as in hub/settings.js, on the useSettings demo data
const st = useSettings()
const MIN = 60000

export const savedAt = st.savedAt

export function useSettingsNotes() {
  const { orgs } = useOrganizations()
  return computed(() => {
    const s = st.state
    const invited = s.users.filter((u) => u.status === 'invited').length
    const ai = s.ai
    const aiReady = ai.enabled && ai.model && ai.providers[ai.model.provider]?.status === 'ok'
    return {
      orgs: { count: orgs.value.length },
      users: { count: s.users.length, note: invited ? t('settings.nav.waiting', invited) : '' },
      roles: { count: s.roles.length },
      sso: { dot: s.sso.enabled ? (s.sso.lastTest?.ok ? 'ok' : 'warn') : null },
      ai: { dot: ai.enabled ? (aiReady ? 'ok' : 'warn') : null },
      api: { count: s.apiTokens.length },
    }
  })
}

/** "General" sections the hub does not have yet */
export const generalExtras = { mail: GeneralMail, overview: GeneralOverview, hub: GeneralHub }

export function useOrgSettings() {
  const org = st.state.org
  const { current, rename } = useOrganizations()
  return {
    form: reactive({
      // The name is visible in the switcher at the top left: keep them together
      name: computed({ get: () => org.name, set: (v) => v.trim() && ((org.name = v), rename(current.value, v)) }),
      contactEmail: toRef(org, 'supportEmail'),
      timezone: toRef(org, 'timezone'),
      weekStart: toRef(org, 'weekStart'),
      timeFormat: toRef(org, 'timeFormat'),
    }),
    slug: org.slug,
    errors: ref({}),
    error: ref(''),
    canEdit: computed(() => useAuth().allowed('org', 'write')),
    load: async () => {},
  }
}

export const dataExtras = { downsample: DataDownsample, backups: DataBackups }

/** The refusal by which the hub asks to confirm a shorter retention period */
export const confirmRequired = () => Object.assign(new Error(t('settings.data.confirm')), { code: 'confirm_required' })

const METRICS_GB = HUB.tsdbGb / 30
const LOGS_GB = 0.9
const gb = (v) => (v >= 1000 ? t('settings.data.tb', { n: num(v / 1000, 1) }) : t('format.gb', { n: num(v, v < 10 ? 1 : 0) }))

export function useRetention() {
  const { data } = st.state
  const days = data.retention
  // Downsampling compresses old metrics about 10 times (a 5 minute step instead of 30 seconds)
  const estimate = computed(() => {
    const ds = data.downsample
    const full = ds.enabled ? Math.min(days.metrics, ds.afterDays) : days.metrics
    return { metrics: METRICS_GB * (full + (days.metrics - full) / (ds.step === '1h' ? 120 : 10)), logs: LOGS_GB * days.logs }
  })
  return {
    days,
    load: async () => {},
    canEdit: computed(() => true),
    hints: computed(() => ({
      metrics: `${t('settings.data.metricsHint')} · ≈ ${gb(estimate.value.metrics)}`,
      logs: `${t('settings.data.logsHint')} · ≈ ${gb(estimate.value.logs)}`,
    })),
    summary: computed(() => {
      const total = t('settings.data.total', { size: gb(estimate.value.metrics + estimate.value.logs) })
      return days.metrics >= 90 && !data.downsample.enabled ? `${total} ${t('settings.data.noDownsample')}` : total
    }),
    async save(key, value, confirm) {
      if (value < days[key] && !confirm) throw confirmRequired()
      days[key] = value
    },
  }
}

export const apiExample = (base) => ({
  description: t('settings.api.howDescription', { url: base }),
  title: t('settings.api.example'),
  code: `curl -H "Authorization: Bearer $KAZAMI_TOKEN" \\\n  "${base}/query?query=host_cpu_usage_percent{project=\\"prod\\"}"`,
})

export function useApiTokens() {
  const view = (x) => ({ ...x, lastUsedAt: x.lastUsedMin == null ? null : Date.now() - Math.max(1, x.lastUsedMin) * MIN })
  return {
    tokens: computed(() => st.state.apiTokens.map(view)),
    load: async () => {},
    create: async (input) => st.createToken(input),
    revoke: async (token) => st.revokeToken(st.state.apiTokens.find((x) => x.id === token.id)),
  }
}

export function useSecurity() {
  const rules = st.state.security
  return {
    rules,
    errors: computed(() => ({})),
    error: computed(() => ''),
    audit: computed(() => st.state.audit.slice(0, 8).map((a) => ({ ...a, action: tr(a.action, a.params) }))),
    load: async () => {},
    // Without a password the only way in is SSO: without working SSO this would lock everyone out
    lockout: computed(() => !rules.passwordLogin && !(st.state.sso.enabled && st.state.sso.lastTest?.ok)),
    withoutMfa: computed(() => {
      const need = (u) => rules.mfa === 'all' || (rules.mfa === 'admins' && ['owner', 'admin'].includes(u.role))
      return st.state.users.filter((u) => u.status === 'active' && u.auth === 'password' && !u.mfa && need(u)).length
    }),
  }
}
