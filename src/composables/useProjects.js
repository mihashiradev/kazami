import { computed, reactive, watch } from 'vue'
import { HOSTS, PROJECTS } from '@/data/mock'
import { LOCALES, t } from '@/i18n'

// Projects: the passport (description, color), the team with roles and retention settings.
// The projects themselves are in PROJECTS (read by the menu, badges, filters), here is
// what is visible only inside a project, and the edits that survive a reload.

export const ME = t('projects.demo.people.danil')

export const ROLES = ['owner', 'admin', 'editor', 'viewer'].map((value) => ({
  value,
  label: t(`projects.roles.${value}`),
  hint: t(`projects.roles.${value}Hint`),
}))
export const roleLabel = (r) => ROLES.find((x) => x.value === r)?.label ?? r

export const TINTS = ['green', 'blue', 'orange', 'ink'].map((value) => ({ value, label: t(`projects.tints.${value}`) }))

export const RETENTION = [7, 14, 30, 90, 180]

const DAY = 86400000
const person = (name, email, role, extra = {}) => ({ name, email, role, ...extra })
const P = (k) => t(`projects.demo.people.${k}`)

// The starting descriptions and names get into the browser as ready text. So that they do not stay
// in the old language after a language change, we recognize them (in any language) and translate anew.
const SEED_DESC = { prod: 'projects.demo.prodDescription', stage: 'projects.demo.stageDescription', edge: 'projects.demo.edgeDescription' }
const SEED_PEOPLE = {
  'danil@kazami.local': 'danil',
  'anna@kazami.local': 'anna',
  'igor@kazami.local': 'igor',
  'maria@kazami.local': 'maria',
  'ksenia@kazami.local': 'ksenia',
  'oleg@kazami.local': 'oleg',
  'pavel@contractor.io': 'pavel',
}
const inAnyLocale = (key, text) => LOCALES.some((l) => t(key, {}, { locale: l.value }) === text)
function relocalize(meta) {
  for (const [id, m] of Object.entries(meta)) {
    const dk = SEED_DESC[id]
    if (dk && inAnyLocale(dk, m.description)) m.description = t(dk)
    for (const p of m.members ?? []) {
      const pk = SEED_PEOPLE[p.email] && `projects.demo.people.${SEED_PEOPLE[p.email]}`
      if (pk && inAnyLocale(pk, p.name)) p.name = t(pk)
    }
  }
  return meta
}

function seeds() {
  const now = Date.now()
  return {
    meta: {
      prod: {
        description: t('projects.demo.prodDescription'),
        createdAt: now - 410 * DAY,
        retentionDays: 30,
        members: [
          person(P('danil'), 'danil@kazami.local', 'owner', { lastMin: 0 }),
          person(P('anna'), 'anna@kazami.local', 'admin', { lastMin: 12 }),
          person(P('igor'), 'igor@kazami.local', 'editor', { lastMin: 95 }),
          person(P('maria'), 'maria@kazami.local', 'editor', { lastMin: 60 * 26 }),
          person(P('ksenia'), 'ksenia@kazami.local', 'viewer', { lastMin: 60 * 24 * 6 }),
        ],
      },
      stage: {
        description: t('projects.demo.stageDescription'),
        createdAt: now - 300 * DAY,
        retentionDays: 14,
        members: [
          person(P('danil'), 'danil@kazami.local', 'owner', { lastMin: 0 }),
          person(P('anna'), 'anna@kazami.local', 'admin', { lastMin: 12 }),
          person(P('oleg'), 'oleg@kazami.local', 'editor', { lastMin: 240 }),
        ],
      },
      edge: {
        description: t('projects.demo.edgeDescription'),
        createdAt: now - 120 * DAY,
        retentionDays: 7,
        members: [
          person(P('danil'), 'danil@kazami.local', 'owner', { lastMin: 0 }),
          person(P('igor'), 'igor@kazami.local', 'admin', { lastMin: 95 }),
          person(P('pavel'), 'pavel@contractor.io', 'editor', { invited: true, invitedAt: now - 2 * DAY }),
        ],
      },
    },
    created: [], // projects created in the interface: { id, name, letter, tint }
    removed: [], // ids of deleted ones (only empty ones created in the interface)
  }
}

// ——— Storage ———
const KEY = 'kazami:projects:v1'
function load() {
  try {
    const raw = window.localStorage.getItem(KEY)
    if (raw) {
      const saved = JSON.parse(raw)
      const base = seeds()
      return { ...base, ...saved, meta: relocalize({ ...base.meta, ...saved.meta }) }
    }
  } catch {
    /* start from the initial settings */
  }
  return seeds()
}
const state = reactive(load())
watch(
  () => state,
  (s) => {
    try {
      window.localStorage.setItem(KEY, JSON.stringify(s))
    } catch {
      /* not saved: lasts until reload */
    }
  },
  { deep: true },
)

// Apply to the shared list: add the created ones, carry over renames and color
for (const p of state.created) if (!PROJECTS.some((x) => x.id === p.id)) PROJECTS.push({ ...p })
for (const p of PROJECTS) {
  const m = state.meta[p.id]
  if (m?.name) p.name = m.name
  if (m?.tint) p.tint = m.tint
  if (m?.letter) p.letter = m.letter
}

const metaOf = (id) =>
  (state.meta[id] ??= { description: '', createdAt: Date.now(), retentionDays: 30, members: [person(ME, 'danil@kazami.local', 'owner', { lastMin: 0 })] })

/** id from the name: "Mobile API" → mobile-api */
const TRANSLIT = { а: 'a', б: 'b', в: 'v', г: 'g', д: 'd', е: 'e', ё: 'e', ж: 'zh', з: 'z', и: 'i', й: 'y', к: 'k', л: 'l', м: 'm', н: 'n', о: 'o', п: 'p', р: 'r', с: 's', т: 't', у: 'u', ф: 'f', х: 'h', ц: 'c', ч: 'ch', ш: 'sh', щ: 'sch', ы: 'y', э: 'e', ю: 'yu', я: 'ya', ь: '', ъ: '', і: 'i', ї: 'yi', є: 'ye', ґ: 'g' }
export function slugify(name) {
  const base = [...name.trim().toLowerCase()]
    .map((ch) => TRANSLIT[ch] ?? ch)
    .join('')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 24)
  let id = base || 'project'
  for (let n = 2; PROJECTS.some((p) => p.id === id); n++) id = `${base}-${n}`
  return id
}

export function useProjects() {
  const projects = computed(() =>
    PROJECTS.map((p) => ({ ...p, ...metaOf(p.id), name: p.name, tint: p.tint, letter: p.letter })),
  )

  return {
    state,
    projects,
    byId: (id) => projects.value.find((p) => p.id === id) ?? null,
    meta: metaOf,

    /** General settings: name, letter, color, description, retention */
    update(id, patch) {
      const p = PROJECTS.find((x) => x.id === id)
      const m = metaOf(id)
      for (const k of ['name', 'letter', 'tint']) {
        if (patch[k] == null) continue
        p[k] = patch[k]
        m[k] = patch[k]
        const c = state.created.find((x) => x.id === id)
        if (c) c[k] = patch[k]
      }
      if (patch.description != null) m.description = patch.description
      if (patch.retentionDays != null) m.retentionDays = patch.retentionDays
    },

    create({ name, tint, description = '' }) {
      const id = slugify(name)
      const p = { id, name: name.trim(), letter: name.trim()[0].toUpperCase(), tint }
      PROJECTS.push(p)
      state.created.push({ ...p })
      state.meta[id] = {
        description,
        createdAt: Date.now(),
        retentionDays: 30,
        members: [person(ME, 'danil@kazami.local', 'owner', { lastMin: 0 })],
      }
      return id
    },

    /** Only an empty project can be deleted: hosts and sources are moved first */
    canRemove: (id) => !HOSTS.some((h) => h.project === id),
    remove(id) {
      const i = PROJECTS.findIndex((p) => p.id === id)
      if (i >= 0) PROJECTS.splice(i, 1)
      const c = state.created.findIndex((p) => p.id === id)
      if (c >= 0) state.created.splice(c, 1)
      delete state.meta[id]
    },

    // ——— Team ———
    invite(id, { email, role }) {
      const members = metaOf(id).members
      if (members.some((m) => m.email === email)) return false
      members.push(person(email.split('@')[0], email, role, { invited: true, invitedAt: Date.now() }))
      return true
    },
    setRole(id, email, role) {
      const m = metaOf(id).members.find((x) => x.email === email)
      if (m) m.role = role
    },
    removeMember(id, email) {
      const list = metaOf(id).members
      const i = list.findIndex((x) => x.email === email)
      if (i >= 0) list.splice(i, 1)
    },
    /** The last owner is left alone, otherwise no one can manage the project */
    isLastOwner: (id, email) => {
      const owners = metaOf(id).members.filter((m) => m.role === 'owner')
      return owners.length === 1 && owners[0].email === email
    },

    resetToSeeds() {
      Object.assign(state, seeds())
    },
  }
}
