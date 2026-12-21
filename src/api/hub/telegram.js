// @ts-check
import { onScopeDispose, ref } from 'vue'
import { api } from '../client'
import { sleep } from '@/lib/time'

// Personal Telegram notifications: the organization's bot writes to a person who has started a chat with it
const POLL_MS = 2000

export function useTelegram() {
  const links = ref(/** @type {any[]} */ ([]))
  /** Whose bot is waiting for Start to be pressed: { org, url, until } */
  const waiting = ref(/** @type {{ org: string, url: string, until: number } | null} */ (null))
  let alive = true
  onScopeDispose(() => (alive = false))

  async function load() {
    links.value = (await api('get', '/me/telegram')).items
  }
  return {
    links,
    waiting,
    load,
    /** Prepares a link to the bot and waits until the person presses Start */
    async start(org) {
      const { url, expiresAt } = await api('post', '/me/telegram/{org}', { params: { org } })
      const mine = (waiting.value = { org, url, until: Date.parse(expiresAt) })
      while (alive && waiting.value?.url === mine.url && Date.now() < mine.until) {
        await sleep(POLL_MS)
        await load().catch(() => {}) // the connection to the hub may drop: ask again
        const l = links.value.find((x) => x.org === org)
        if (l?.linked) break
        if (l?.error) {
          waiting.value = null
          throw new Error(l.error)
        }
      }
      if (waiting.value?.url === mine.url) waiting.value = null
    },
    cancel: () => (waiting.value = null),
    async unlink(org) {
      await api('delete', '/me/telegram/{org}', { params: { org } })
      await load()
    },
  }
}
