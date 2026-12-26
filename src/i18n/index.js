import { createI18n } from 'vue-i18n'
import { pluralRules } from './plural'

// Interface translations. The language is chosen in the profile and kept in the browser; with a hub, also in the account.
// Changing the language reloads the page: this way labels assembled in modules on load
// (menus, catalogs, reference lists) are always in the same language as the rest of the interface.
//
// Dictionaries: src/i18n/locales/<language>/<section>.js, each exports an object by default.
// The file name is the key namespace: locales/ru/nav.js → t('nav.overview'), locales/ru/settings.demo.js → t('settings.demo.…').
// All dictionaries of a language are collected in hub/<language>.js, together with demo data texts — in demo/<language>.js.
// Plurals: 'хост | хоста | хостов' (ru, uk) and 'host | hosts' (en), the call is t('ns.hosts', n), {n} in the text.
// plural.js says how many forms a language has. A new language: a dictionary folder, files in hub/ and demo/, a line in LOCALES,
// the plural form, internal/i18n/<language>.toml and src/docs/<language>. npm run i18n:check tells what is missing.

export const LOCALES = [
  { value: 'en', label: 'English', tag: 'en-US' },
  { value: 'cs', label: 'Čeština', tag: 'cs-CZ' },
  { value: 'de', label: 'Deutsch', tag: 'de-DE' },
  { value: 'es', label: 'Español', tag: 'es-ES' },
  { value: 'fr', label: 'Français', tag: 'fr-FR' },
  { value: 'it', label: 'Italiano', tag: 'it-IT' },
  { value: 'hu', label: 'Magyar', tag: 'hu-HU' },
  { value: 'nl', label: 'Nederlands', tag: 'nl-NL' },
  { value: 'pl', label: 'Polski', tag: 'pl-PL' },
  { value: 'pt', label: 'Português', tag: 'pt-PT' },
  { value: 'ro', label: 'Română', tag: 'ro-RO' },
  { value: 'sk', label: 'Slovenčina', tag: 'sk-SK' },
  { value: 'sv', label: 'Svenska', tag: 'sv-SE' },
  { value: 'ru', label: 'Русский', tag: 'ru-RU' },
  { value: 'uk', label: 'Українська', tag: 'uk-UA' },
]

const KEY = 'kazami:lang'
const DEMO = import.meta.env.VITE_DEMO === '1'
const DEMO_LANG = 'ru'

function initialLocale() {
  try {
    const saved = localStorage.getItem(KEY)
    if (LOCALES.some((l) => l.value === saved)) return saved
  } catch {
    /* no localStorage — the default */
  }
  // First visit: the browser's language. The demo always starts in Russian
  if (DEMO) return DEMO_LANG
  const own = navigator.languages.map((l) => l.slice(0, 2).toLowerCase()).find((l) => LOCALES.some((x) => x.value === l))
  return own ?? 'en'
}

// The hub loads the dictionary of one language. The demo also loads those it was opened in here: saved in the browser
// texts are translated from them to the current one (relocalize)
const load = import.meta.env.VITE_DEMO === '1' ? import.meta.glob('./demo/*.js', { import: 'default' }) : import.meta.glob('./hub/*.js', { import: 'default' })

export const locale = initialLocale()

const SEEN = 'kazami:langs'
function seenLocales() {
  try {
    const before = JSON.parse(localStorage.getItem(SEEN)) ?? ['ru', 'uk', 'en'] // the list appeared together with the other languages
    const now = [...new Set([...before, locale])].filter((x) => LOCALES.some((l) => l.value === x))
    localStorage.setItem(SEEN, JSON.stringify(now))
    return now
  } catch {
    return [locale]
  }
}
/** Languages whose dictionaries are loaded: the current one, and in the demo the previous ones too */
export const LOADED = DEMO ? seenLocales() : [locale]

// { ru: { nav: {...}, common: {...} }, uk: {...}, en: {...} }
const messages = Object.fromEntries(
  await Promise.all(
    Object.entries(load)
      .map(([path, get]) => [path.slice(-5, -3), get])
      .filter(([lang]) => LOADED.includes(lang))
      .map(async ([lang, get]) => [lang, await get()]),
  ),
)

export const i18n = createI18n({
  legacy: false,
  globalInjection: true,
  locale,
  fallbackLocale: false, // the dictionaries are complete, i18n:check verifies this
  messages,
  pluralRules,
  missingWarn: false,
  fallbackWarn: false,
})

/** Translation outside components and in <script setup>: t('nav.overview'), t('hosts.count', n), t('x', { name }) */
export const t = (...args) => i18n.global.t(...args)

/** Whether the key exists */
export const te = (key) => i18n.global.te(key)

/** BCP 47 tag for Intl and toLocale*String: 'de-DE' */
export const localeTag = () => LOCALES.find((l) => l.value === locale).tag

const names = new Intl.DisplayNames([localeTag()], { type: 'language' })
/** Name of the language in the current language: de → "German" */
export const languageName = (value) => names.of(value)

/**
 * Demo text saved in the browser in another language — in the current one.
 * If value matches the translation of key in any language, return the translation in the current one; otherwise (a person's text) as is.
 */
export function relocalize(value, key) {
  if (typeof value !== 'string') return value
  return LOADED.some((lang) => i18n.global.t(key, {}, { locale: lang }) === value) ? t(key) : value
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
