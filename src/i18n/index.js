import { createI18n } from 'vue-i18n'

// Interface translations. The language is chosen in the profile and kept in the browser; with a hub, also in the account.
// Changing the language reloads the page: this way labels assembled in modules on load
// (menus, catalogs, reference lists) are always in the same language as the rest of the interface.
//
// Dictionaries: src/i18n/locales/<language>/<section>.js, each exports an object by default.
// The file name is the key namespace: locales/ru/nav.js → t('nav.overview'), locales/ru/settings.demo.js → t('settings.demo.…').
// All dictionaries of a language are collected in hub/<language>.js, together with demo data texts — in demo/<language>.js.
// Plurals: 'хост | хоста | хостов' (ru, uk) and 'host | hosts' (en), the call is t('ns.hosts', n), {n} in the text.

export const LOCALES = [
  { value: 'ru', label: 'Русский', tag: 'ru-RU' },
  { value: 'uk', label: 'Українська', tag: 'uk-UA' },
  { value: 'en', label: 'English', tag: 'en-US' },
]

const KEY = 'kazami:lang'
const FALLBACK = 'ru'
const DEMO = import.meta.env.VITE_DEMO === '1'

function initialLocale() {
  try {
    const saved = localStorage.getItem(KEY)
    if (LOCALES.some((l) => l.value === saved)) return saved
  } catch {
    /* no localStorage — the default */
  }
  // First visit: the browser's language. The demo always starts in Russian
  if (DEMO) return FALLBACK
  const own = navigator.languages.map((l) => l.slice(0, 2).toLowerCase()).find((l) => LOCALES.some((x) => x.value === l))
  return own ?? 'en'
}

// The hub loads the dictionary of one language. The demo loads all: texts saved in the browser are translated from any language (relocalize)
const load = import.meta.env.VITE_DEMO === '1' ? import.meta.glob('./demo/*.js', { import: 'default' }) : import.meta.glob('./hub/*.js', { import: 'default' })

// Slavic forms: "1 хост, 2 хоста, 5 хостов". If there are two variants — as in English.
function slavic(choice, choicesLength) {
  const n = Math.abs(choice)
  if (choicesLength < 3) return n === 1 ? 0 : 1
  const a = n % 100
  const b = n % 10
  if (a > 10 && a < 20) return 2
  if (b === 1) return 0
  if (b > 1 && b < 5) return 1
  return 2
}

export const locale = initialLocale()

// { ru: { nav: {...}, common: {...} }, uk: {...}, en: {...} }
const messages = Object.fromEntries(
  await Promise.all(
    Object.entries(load)
      .map(([path, get]) => [path.slice(-5, -3), get])
      .filter(([lang]) => DEMO || lang === locale)
      .map(async ([lang, get]) => [lang, await get()]),
  ),
)

export const i18n = createI18n({
  legacy: false,
  globalInjection: true,
  locale,
  fallbackLocale: FALLBACK,
  messages,
  pluralRules: { ru: slavic, uk: slavic },
  missingWarn: false,
  fallbackWarn: false,
})

/** Translation outside components and in <script setup>: t('nav.overview'), t('hosts.count', n), t('x', { name }) */
export const t = (...args) => i18n.global.t(...args)

/** Whether the key exists in the current language or in the fallback */
export const te = (key) => i18n.global.te(key) || i18n.global.te(key, FALLBACK)

/** BCP 47 tag for Intl and toLocale*String: 'ru-RU' | 'uk-UA' | 'en-US' */
export const localeTag = () => LOCALES.find((l) => l.value === locale)?.tag ?? 'ru-RU'

/**
 * Demo text saved in the browser in another language — in the current one.
 * If value matches the translation of key in any language, return the translation in the current one; otherwise (a person's text) as is.
 */
export function relocalize(value, key) {
  if (typeof value !== 'string') return value
  return LOCALES.some((l) => i18n.global.t(key, {}, { locale: l.value }) === value) ? t(key) : value
}

export function setLocale(value) {
  if (value === locale || !LOCALES.some((l) => l.value === value)) return
  try {
    localStorage.setItem(KEY, value)
  } catch {
    return // without storage a reload would bring back the previous language
  }
  location.reload()
}

if (typeof document !== 'undefined') document.documentElement.lang = locale
