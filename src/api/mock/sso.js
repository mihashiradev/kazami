import { computed, reactive, ref, toRef } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { tr, useSettings } from '@/composables/useSettings'
import { INSTANCE } from './instance'

const wait = (ms) => new Promise((r) => setTimeout(r, ms))

// The same single sign-on as in hub/sso.js, on the useSettings demo data
export function useSso() {
  const st = useSettings()
  const auth = useAuth()
  const s = st.state.sso
  const pick = (from, ...keys) => Object.fromEntries(keys.map((k) => [k, toRef(from, k)]))
  const base = INSTANCE.publicUrl.replace(/\/$/, '')
  return {
    form: reactive({
      ...pick(s, 'enabled', 'protocol', 'provider', 'jit', 'defaultRole', 'domains', 'enforce', 'mappings'),
      ...pick(s.oidc, 'issuer', 'clientId', 'scopes', 'claimEmail', 'claimName', 'claimGroups'),
      ...pick(s.saml, 'metadataUrl', 'fingerprint'),
    }),
    errors: ref({}),
    error: ref(''),
    canEdit: computed(() => auth.allowed('org', 'write')),
    roles: computed(() => st.state.roles.filter((r) => r.id !== 'owner')),
    roleName: st.roleName,
    secret: computed(() => s.oidc.secret),
    lastTest: computed(() => s.lastTest && { ...s.lastTest, error: tr(s.lastTest.error) }),
    hub: computed(() => ({
      redirectUrl: `${base}/auth/oidc/callback`,
      acsUrl: `${base}/auth/saml/acs`,
      entityId: `${base}/auth/saml/metadata`,
      samlAvailable: base.startsWith('https://'),
    })),
    load: async () => {},
    setSecret: async (secret) => st.setSsoSecret(secret),
    async test() {
      await wait(1300)
      st.testSso()
    },
    testLogin: null, // there is no provider in the demo
    watchTest: () => () => {},
    addMapping: () => st.addMapping(),
    removeMapping: (m) => st.removeMapping(m),
  }
}
