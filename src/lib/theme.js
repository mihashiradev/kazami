import { readonly, ref } from 'vue'

// Theme: light, dark or same as the system. Lives in the browser, not in the profile: a night-time laptop and
// a wall screen have different ones. public/theme.js sets it before the page loads; the key and rules are shared.
const KEY = 'kazami:theme'
export const THEMES = ['light', 'dark', 'system']

const system = window.matchMedia('(prefers-color-scheme: dark)')

function saved() {
  try {
    const v = localStorage.getItem(KEY)
    return THEMES.includes(v) ? v : 'light'
  } catch {
    return 'light' // storage is blocked
  }
}

const choice = ref(saved())

function apply() {
  const dark = choice.value === 'dark' || (choice.value === 'system' && system.matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', dark ? '#141517' : '#ffffff')
}

system.addEventListener('change', apply)
// The theme was changed in another tab
window.addEventListener('storage', (e) => {
  if (e.key !== KEY) return
  choice.value = saved()
  apply()
})
apply()

export const theme = readonly(choice)

export function setTheme(value) {
  choice.value = value
  try {
    localStorage.setItem(KEY, value)
  } catch {
    // not saved: it lasts until a reload
  }
  apply()
}
