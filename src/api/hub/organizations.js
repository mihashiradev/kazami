// @ts-check
import { computed, ref, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'

// Organizations the person belongs to. The current one comes with the profile
const auth = useAuth()
const view = (o) => ({ ...o, createdAt: Date.parse(o.createdAt) })
const list = ref(/** @type {any[]} */ ([]))
const current = computed(() => (auth.org.value ? view(auth.org.value) : null))
const manages = (o) => ['owner', 'admin'].includes(o.role)

const orgs = computed(() => (list.value.some((o) => o.id === current.value?.id) ? list.value : current.value ? [current.value] : []))
async function load() {
  list.value = (await api('get', '/orgs')).items.map(view)
}

// The hub will refuse until a second factor is set up: then load after the setup
watch(
  () => !auth.mustSetupMfa.value && auth.org.value?.id,
  (id) => {
    if (id) load().catch(() => {})
    else list.value = []
  },
  { immediate: true },
)

// Everything on screen belongs to the previous organization, so the page is opened anew.
const open = (path) => location.assign(path)
const samePage = () => (location.pathname.startsWith('/projects/') ? '/projects' : location.pathname)

async function change(o, body) {
  await api('patch', '/orgs/{org}', { params: { org: o.slug }, body })
  if (o.id === current.value?.id) await auth.reload()
  await load()
}
async function gone(o) {
  if (o.id === current.value?.id) return open('/')
  await load()
}

export function useOrganizations() {
  return {
    orgs,
    current,
    /** Those who already manage at least one can create organizations */
    canCreate: computed(() => orgs.value.some(manages)),
    load,
    async select(o) {
      if (o.id === current.value?.id) return
      await api('post', '/orgs/{org}/switch', { params: { org: o.slug } })
      open(samePage())
    },
    /** A link from a notification may lead to another organization: true — the page is about to reopen */
    async follow(slug) {
      if (!slug || slug === current.value?.slug) return false
      await load()
      if (!list.value.some((o) => o.slug === slug)) return false
      await api('post', '/orgs/{org}/switch', { params: { org: slug } })
      location.reload()
      return true
    },
    /**
     * @param {string} name
     * @param {{ tint?: any, slug?: string, copyFrom?: string | null, starters?: boolean }} [options]
     */
    async create(name, { tint, slug, copyFrom, starters = true } = {}) {
      const o = await api('post', '/orgs', { body: { name, ...(tint && { tint }), ...(slug && { slug }), ...(copyFrom && { copyFrom }), starters } })
      await load()
      return view(o)
    },
    /** Invite people to an organization that is not the current one yet */
    async invite(o, emails) {
      return (await api('post', '/orgs/{org}/invites', { params: { org: o.slug }, body: { emails, role: 'editor' } })).items
    },
    rename: (o, name) => change(o, { name }),
    setTint: (o, tint) => change(o, { tint }),
    async remove(o, name) {
      await api('delete', '/orgs/{org}', { params: { org: o.slug }, body: { name } })
      await gone(o)
    },
    async leave(o) {
      await api('post', '/orgs/{org}/leave', { params: { org: o.slug } })
      await gone(o)
    },
    // Only the hub knows whether the address is taken by an organization the person is not in
    slugTaken: (slug) => orgs.value.some((o) => o.slug === slug),
    canEdit: (o) => o.permissions?.org === 'write',
    canDelete: (o) => o.role === 'owner' && orgs.value.length > 1,
    canLeave: (o) => o.role !== 'owner' && orgs.value.length > 1,
  }
}
