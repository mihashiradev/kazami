// @ts-check
import { ref, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'

// Personal interface settings: list view, "Overview" layout. Stored on the hub and
// come with the profile, so they are the same in all browsers.
const auth = useAuth()
/** Changed in this tab: the profile does not know about it yet */
const local = new Map()
const waiting = new Set()
let round = 0
watch(() => auth.user.value?.id, () => (round++, local.clear(), waiting.clear()), { flush: 'sync' })

/** Why the last setting was not saved */
export const prefsFailed = ref('')
export const readPref = (key) => (local.has(key) ? local.get(key) : auth.savedPrefs()[key])

/** @param {string} key @param {unknown} value */
export async function writePref(key, value) {
  local.set(key, value)
  if (waiting.has(key)) return // the previous value is still on its way: the latest one will follow
  waiting.add(key)
  const mine = round
  try {
    let sent
    do {
      sent = local.get(key)
      await api('patch', '/me/prefs/{key}', { params: { key }, body: { value: sent } })
      if (mine !== round) return
    } while (sent !== local.get(key))
    prefsFailed.value = ''
  } catch (e) {
    if (mine === round) prefsFailed.value = e.text ?? String(e)
  }
  waiting.delete(key)
}

/** Each organization has its own setting */
export const orgPref = (name) => (auth.org.value ? `${name}:${auth.org.value.id}` : '')
/** Whose settings these are: if the person changed, they must be read again */
export const prefsOwner = () => auth.user.value?.id ?? ''
