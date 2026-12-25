import { ref, computed, watch } from 'vue'
import { useSettings } from '@/composables/useSettings'
import { amountKey, byAmount } from '@/data/amountMock'
import { ORGS } from '@/data/mock'
import { slugify } from '@/lib/slug'
import { ORG_TINTS } from '@/lib/orgs'
import { relocalize } from '@/i18n'

const STORAGE_KEY = amountKey('kazami.orgs.v1')
const DAY = 86400000

// My role and team size in the demo organizations; in those I created I am the owner and alone
const SEED_META = {
  kazami: { role: 'owner', members: byAmount(8, { partial: 3, min: 1, empty: 1 }), createdAt: Date.now() - 410 * DAY },
  acme: { role: 'admin', members: 26, createdAt: Date.now() - 260 * DAY },
  northwind: { role: 'editor', members: 5, createdAt: Date.now() - 120 * DAY },
  orbita: { role: 'owner', members: 2, createdAt: Date.now() - 30 * DAY },
}
const withMeta = (o) => ({ role: 'owner', members: 1, createdAt: Date.now(), slug: o.id, ...SEED_META[o.id], ...o })

function load() {
  try {
    return JSON.parse(localStorage.getItem(STORAGE_KEY))
  } catch {
    return null
  }
}

const saved = load()
// Demo organizations from mock: the name in the current language, if it has not been renamed
const SEED_NAMES = { orbita: 'mock.org.orbita' }
const seedName = (o) => (SEED_NAMES[o.id] ? { ...o, name: relocalize(o.name, SEED_NAMES[o.id]) } : o)
const orgs = ref((saved?.orgs?.length ? saved.orgs.map(seedName) : ORGS).map(withMeta))
const currentId = ref(saved?.currentId ?? orgs.value[0].id)

watch(
  [orgs, currentId],
  () => localStorage.setItem(STORAGE_KEY, JSON.stringify({ orgs: orgs.value, currentId: currentId.value })),
  { deep: true },
)

const current = computed(() => orgs.value.find((o) => o.id === currentId.value) ?? orgs.value[0])
const byId = (id) => orgs.value.find((o) => o.id === id)
const clean = (name) => name.trim().replace(/\s+/g, ' ')

// The "General" settings also show the name of the current organization
const st = useSettings()
watch(
  () => current.value.name,
  (name) => (st.state.org.name = name),
)

async function create(name, { tint, slug, copyFrom = null } = {}) {
  const n = clean(name)
  const org = withMeta({
    id: `org-${Date.now().toString(36)}`,
    name: n,
    hosts: 0,
    tint: ORG_TINTS.includes(tint) ? tint : ORG_TINTS[orgs.value.length % ORG_TINTS.length],
    slug: slug || slugify(n) || `org-${orgs.value.length + 1}`,
    copiedFrom: copyFrom,
    createdAt: Date.now(),
  })
  orgs.value.push(org)
  return org
}

// Delete or leave: if we are leaving the current one, switch
async function drop(o) {
  orgs.value = orgs.value.filter((x) => x.id !== o.id)
  if (currentId.value === o.id) currentId.value = orgs.value[0].id
}

export function useOrganizations() {
  return {
    orgs,
    current,
    canCreate: computed(() => true),
    load: async () => {},
    select: async (o) => (currentId.value = o.id),
    follow: async () => false,
    create,
    async invite(o, emails) {
      byId(o.id).members += emails.length
      return emails.map((email) => ({ id: email, email, sent: true }))
    },
    async rename(o, name) {
      byId(o.id).name = clean(name)
    },
    async setTint(o, tint) {
      byId(o.id).tint = tint
    },
    remove: drop,
    leave: drop,
    slugTaken: (slug) => orgs.value.some((o) => o.slug === slug),
    canEdit: (o) => ['owner', 'admin'].includes(o.role),
    // Only an owner deletes; an owner cannot just leave and has to transfer ownership first
    canDelete: (o) => o.role === 'owner' && orgs.value.length > 1,
    canLeave: (o) => o.role !== 'owner' && orgs.value.length > 1,
  }
}
