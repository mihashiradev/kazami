// People in the interface: initials and avatar color (stable for one address)
import { hash } from './random'
import { i18n, LOCALES, t } from '@/i18n'

const COLORS = ['#2f5f9e', '#c46d3b', '#3f7d54', '#7a5ea8', '#a0524e', '#4d7f8c']

export function initials(name) {
  const parts = name.trim().split(/\s+/)
  return (parts.length > 1 ? parts[0][0] + parts[1][0] : parts[0][0]).toUpperCase()
}

export const avatarColor = (email) => COLORS[hash(email) % COLORS.length]

// ——— Demo people ———
// Names of the initial users live in the projects.demo.people dictionary and are translated with the interface.
const PEOPLE_NS = 'projects.demo.people'
export const demoName = (key) => t(`${PEOPLE_NS}.${key}`)

// A name in any language → the key. Needed so that data from localStorage saved in another language shows in the current one.
let byName = null
function nameIndex() {
  if (byName) return byName
  byName = new Map()
  for (const { value } of LOCALES) {
    const people = i18n.global.getLocaleMessage(value)?.projects?.demo?.people ?? {}
    for (const [key, name] of Object.entries(people)) byName.set(name, key)
  }
  return byName
}

/** If the string is a demo name in some language, return it in the current one; otherwise as is */
export function localName(name) {
  const key = typeof name === 'string' && nameIndex().get(name)
  return key ? demoName(key) : name
}

/** Walk the saved state and translate demo names in the fields that hold people */
const NAME_FIELDS = new Set(['name', 'by', 'createdBy', 'topUser', 'author', 'actor', 'invitedBy'])
export function relocalizeNames(obj) {
  if (Array.isArray(obj)) obj.forEach(relocalizeNames)
  else if (obj && typeof obj === 'object') {
    for (const [k, v] of Object.entries(obj)) {
      if (typeof v === 'string' && NAME_FIELDS.has(k)) obj[k] = localName(v)
      else if (v && typeof v === 'object') relocalizeNames(v)
    }
  }
  return obj
}
