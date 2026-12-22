import { ref } from 'vue'

// The same settings as in hub/prefs.js: in the demo they stay in the browser.
// If storage is unavailable (private mode, embedding), they live until reload.
export const prefsFailed = ref('')

export function readPref(key) {
  try {
    return JSON.parse(window.localStorage.getItem(`kazami:${key}`)) ?? undefined
  } catch {
    return undefined
  }
}

export function writePref(key, value) {
  try {
    window.localStorage.setItem(`kazami:${key}`, JSON.stringify(value))
  } catch {
    // not saved: no harm, it is only a convenience
  }
}

export const orgPref = (name) => `${name}:v1`
export const prefsOwner = () => 'demo'
