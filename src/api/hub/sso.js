// @ts-check
import { computed, reactive, ref } from 'vue'
import { api } from '../client'
import { savedAt, useAutosave } from './autosave'
import { useAuth } from './auth'
import { useMembers } from './members'
import { RESOURCES } from '@/lib/rbac'
import { t } from '@/i18n'

// Single sign-on: connecting to the provider, creating people, groups and roles
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const params = () => ({ org: org() })
const CHANNEL = 'kazami-sso-test'
const HTTPS = /^https:\/\/[^\s/]+/
const DOMAIN = /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/i

/** The page the provider returns to after a test sign-in reports it to the settings */
export function announceSsoTest() {
  const ch = new BroadcastChannel(CHANNEL)
  ch.postMessage('done')
  ch.close()
}

const VALID = {
  issuer: (v) => !v || HTTPS.test(v),
  metadataUrl: (v) => !v || HTTPS.test(v),
  fingerprint: (v) => !v || v.replace(/[^0-9a-f]/gi, '').length === 64,
  claimEmail: (v) => !!v,
  claimName: (v) => !!v,
  scopes: (v) => v.length > 0,
  domains: (v) => v.every((d) => DOMAIN.test(d)),
  mappings: (v) => v.every((m) => m.group),
}

let seq = 0
const mappingOf = (m) => ({ id: `m${++seq}`, ...m })

function formOf(s) {
  return {
    enabled: s.enabled,
    protocol: s.protocol,
    provider: s.provider,
    issuer: s.oidc.issuer,
    clientId: s.oidc.clientId,
    scopes: s.oidc.scopes,
    metadataUrl: s.saml.metadataUrl,
    fingerprint: s.saml.fingerprint,
    claimEmail: s.claims.email,
    claimName: s.claims.name,
    claimGroups: s.claims.groups,
    jit: s.jit,
    defaultRole: s.defaultRole,
    domains: s.domains,
    enforce: s.enforce,
    mappings: s.mappings.map(mappingOf),
  }
}

export function useSso() {
  const { state: members, load: loadMembers, roleName } = useMembers()
  const form = reactive(/** @type {ReturnType<typeof formOf>} */ ({ domains: [], scopes: [], mappings: [] }))
  const saved = ref(/** @type {any} */ (null))
  let version = 0

  function took(fresh) {
    version = fresh.version
    saved.value = fresh
  }
  async function load() {
    const fresh = await api('get', '/orgs/{org}/settings/sso', { params: params() })
    took(fresh)
    saver.reset(formOf(fresh))
  }
  const send = async (body) => {
    try {
      took(await api('patch', '/orgs/{org}/settings/sso', { params: params(), body, version }))
    } catch (e) {
      if (e.code === 'version_mismatch') await load() // someone else changed the settings — show their version
      throw e
    }
  }
  const saver = useAutosave(
    form,
    ({ mappings, ...body }) => send({ ...body, ...(mappings && { mappings: mappings.map(({ group, role }) => ({ group, role })) }) }),
    { valid: (k, v) => VALID[k]?.(v) ?? true, undo: ['enabled', 'enforce', 'protocol'] },
  )

  return {
    form,
    errors: saver.errors,
    error: saver.error,
    /** Any role can be granted through the provider, so full rights are required too */
    canEdit: computed(() => RESOURCES.every((r) => auth.allowed(r.key, 'write'))),
    roles: computed(() => (members.roles.length ? members.roles.filter((r) => r.id !== 'owner') : [])),
    roleName,
    secret: computed(() => {
      const s = saved.value?.oidc.secret
      return s?.setAt ? { last4: s.last4, setAt: Date.parse(s.setAt) } : null
    }),
    lastTest: computed(() => {
      const r = saved.value?.lastTest
      return r ? { ...r, at: Date.parse(r.at) } : null
    }),
    hub: computed(() => saved.value?.hub ?? {}),
    async load() {
      await Promise.all([load(), auth.allowed('users') ? loadMembers() : null])
    },
    async setSecret(secret) {
      await saver.flush()
      await send({ secret })
      savedAt.value = Date.now()
    },
    async test() {
      await saver.flush()
      took(await api('post', '/orgs/{org}/settings/sso/test', { params: params() }))
    },
    /** Sign in at the provider in a separate window: the session and settings do not change, only the check result comes back */
    async testLogin() {
      // Open the window before the requests: otherwise the browser treats it as a popup ad
      const win = window.open('about:blank', 'kazami-sso-test', 'popup,width=520,height=680')
      if (!win) throw new Error(t('settings.sso.popupBlocked'))
      await saver.flush()
      const path = saved.value.protocol === 'saml' ? '/auth/saml/start' : '/auth/oidc/start'
      win.location.replace(`${path}?${new URLSearchParams({ org: org(), test: '1' })}`)
    },
    /** Wait for the test sign-in result while the screen is open. Returns a function that stops waiting */
    watchTest() {
      const ch = new BroadcastChannel(CHANNEL)
      ch.onmessage = async () => took(await api('get', '/orgs/{org}/settings/sso', { params: params() }))
      return () => ch.close()
    },
    addMapping: () => form.mappings.push(mappingOf({ group: '', role: 'viewer' })),
    removeMapping: (m) => form.mappings.splice(form.mappings.indexOf(m), 1),
  }
}
