// Hub watchdog: whom the agent tells if the hub itself goes down. Same rules as in the agent (agent/config, agent/watch)

/** The language of agent messages: it has three sets of texts of its own */
export const watchLang = (locale) => (['en', 'ru', 'uk'].includes(locale) ? locale : 'en')

/** How many minutes the hub must stay silent; 3, as in an agent without this setting */
export const WATCH_AFTER = [1, 3, 5, 10]
export const WATCH_AFTER_DEFAULT = 3

const BOT = /^\d{3,20}:[A-Za-z0-9_-]{20,100}$/
const CHAT = /^(@[A-Za-z][A-Za-z0-9_]{3,63}|-?\d{1,20})$/

/** An address for the command: no spaces, quotes or substitutions */
const isAddress = (text) => {
  if (/[\s'"\\`]/.test(text)) return false
  try {
    const u = new URL(text)
    return (u.protocol === 'https:' || u.protocol === 'http:') && !!u.host
  } catch {
    return false
  }
}

/** Which fields of a custom address are filled in wrong: { token, chat, url }. Empty ones are just not ready */
export function watchErrors(own) {
  const bad = (text, ok) => !!text.trim() && !ok(text.trim())
  return own.type === 'telegram'
    ? { token: bad(own.token, (s) => BOT.test(s)), chat: bad(own.chat, (s) => CHAT.test(s)) }
    : { url: bad(own.url, isAddress) }
}

export function watchFilled(own) {
  const need = own.type === 'telegram' ? [own.token, own.chat] : [own.url]
  return need.every((s) => s.trim()) && !Object.values(watchErrors(own)).some(Boolean)
}

/** Agent variables: [name, value] */
export function watchEnv({ given, own, after, locale }) {
  const out = []
  if (given) out.push(['KAZAMI_WATCH_CHANNELS', given])
  if (own?.type === 'telegram') out.push(['KAZAMI_WATCH_TELEGRAM_TOKEN', own.token.trim()], ['KAZAMI_WATCH_TELEGRAM_CHAT', own.chat.trim()])
  if (own?.type === 'webhook') out.push(['KAZAMI_WATCH_WEBHOOK', own.url.trim()])
  if (!out.length) return out
  if (after !== WATCH_AFTER_DEFAULT) out.push(['KAZAMI_WATCH_AFTER', `${after}m`])
  if (own && watchLang(locale) !== 'en') out.push(['KAZAMI_WATCH_LANG', watchLang(locale)])
  return out
}

/** A value for a bash command: an address may contain & and ? */
export const shellValue = (v) => (/^[\w@:.,/=+-]*$/.test(v) ? v : `'${v}'`)
/** A value for compose: in quotes, with $ doubled, otherwise it is a substitution */
export const composeValue = (v) => JSON.stringify(v.replaceAll('$', '$$$$'))
