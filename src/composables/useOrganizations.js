import { ref, computed, watch } from 'vue'
import { ORGS } from '@/data/mock'
import { relocalize } from '@/i18n'

const STORAGE_KEY = 'kazami.orgs.v1'
export const ORG_TINTS = ['blue', 'green', 'orange', 'ink']
const DAY = 86400000

// My role and team size in the demo organizations; in those I created I am the owner and alone
const SEED_META = {
  kazami: { role: 'owner', members: 8, createdAt: Date.now() - 410 * DAY },
  acme: { role: 'admin', members: 26, createdAt: Date.now() - 260 * DAY },
  northwind: { role: 'editor', members: 5, createdAt: Date.now() - 120 * DAY },
  orbita: { role: 'owner', members: 2, createdAt: Date.now() - 30 * DAY },
}
const withMeta = (o) => ({ role: 'owner', members: 1, createdAt: Date.now(), slug: o.id, ...SEED_META[o.id], ...o })

// The organization address from its name: "Acme Hosting" → acme-hosting
const LAT = { а: 'a', б: 'b', в: 'v', г: 'g', д: 'd', е: 'e', ё: 'e', ж: 'zh', з: 'z', и: 'i', й: 'y', к: 'k', л: 'l', м: 'm', н: 'n', о: 'o', п: 'p', р: 'r', с: 's', т: 't', у: 'u', ф: 'f', х: 'h', ц: 'ts', ч: 'ch', ш: 'sh', щ: 'sch', ъ: '', ы: 'y', ь: '', э: 'e', ю: 'yu', я: 'ya', і: 'i', ї: 'yi', є: 'ye', ґ: 'g' }
export const slugify = (name) =>
  [...name.toLowerCase()]
    .map((c) => LAT[c] ?? c)
    .join('')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 32)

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

function select(id) {
  currentId.value = id
}

function create(name, { switchTo = true, tint, slug, members = 1, copiedFrom = null } = {}) {
  const n = clean(name)
  if (!n) return null
  const org = withMeta({
    id: `org-${Date.now().toString(36)}`,
    name: n,
    hosts: 0,
    tint: ORG_TINTS.includes(tint) ? tint : ORG_TINTS[orgs.value.length % ORG_TINTS.length],
    slug: slug || slugify(n) || `org-${orgs.value.length + 1}`,
    members,
    copiedFrom,
    createdAt: Date.now(),
  })
  orgs.value.push(org)
  if (switchTo) currentId.value = org.id
  return org
}

function rename(id, name) {
  const n = clean(name)
  const org = byId(id)
  if (org && n) org.name = n
}

function setTint(id, tint) {
  const org = byId(id)
  if (org && ORG_TINTS.includes(tint)) org.tint = tint
}

// Delete or leave: the last organization cannot be left; if we are leaving the current one, switch
function drop(id) {
  if (orgs.value.length < 2) return false
  orgs.value = orgs.value.filter((o) => o.id !== id)
  if (currentId.value === id) currentId.value = orgs.value[0].id
  return true
}

export function useOrganizations() {
  return {
    orgs,
    current,
    select,
    create,
    rename,
    setTint,
    remove: drop,
    leave: drop,
    // Only an owner deletes; an owner cannot just leave and has to transfer ownership first
    slugTaken: (slug) => orgs.value.some((o) => o.slug === slug),
    canDelete: (o) => o.role === 'owner' && orgs.value.length > 1,
    canLeave: (o) => o.role !== 'owner' && orgs.value.length > 1,
  }
}
