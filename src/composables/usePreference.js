import { ref, watch } from 'vue'

// An interface setting that survives a reload: list view, grouping and so on.
// Kept in localStorage; if it is unavailable (private mode, embedding),
// it works as a plain ref.
export function usePreference(key, fallback, allowed = null) {
  const storageKey = `kazami:${key}`
  let initial = fallback
  try {
    const saved = window.localStorage.getItem(storageKey)
    if (saved != null) {
      const parsed = JSON.parse(saved)
      if (!allowed || allowed.includes(parsed)) initial = parsed
    }
  } catch {
    // no access to storage: stay with the default value
  }

  const value = ref(initial)
  watch(value, (v) => {
    try {
      window.localStorage.setItem(storageKey, JSON.stringify(v))
    } catch {
      // not saved: no harm, it is only a convenience
    }
  })
  return value
}
