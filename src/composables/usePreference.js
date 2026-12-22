import { ref, watch } from 'vue'
import { readPref, writePref } from '@backend/prefs'

// An interface setting that survives a reload: list view, grouping and so on.
export function usePreference(key, fallback, allowed = null) {
  const saved = readPref(key)
  const value = ref(saved === undefined || (allowed && !allowed.includes(saved)) ? fallback : saved)
  watch(value, (v) => writePref(key, v))
  return value
}
