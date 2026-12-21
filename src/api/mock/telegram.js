import { ref } from 'vue'
import { useAuth } from './auth'
import { sleep } from '@/lib/time'

// Telegram linking in the demo: there is no bot, so the chat is "found" by itself after a couple of seconds
const KEY = 'kazami:telegram:v1'

export function useTelegram() {
  const auth = useAuth()
  const { slug, id, name } = auth.org.value
  const org = slug ?? id
  const link = (linked) => ({ org, orgName: name, ready: true, linked, username: linked ? 'kazami_demo' : '', error: '' })
  const links = ref([link(localStorage.getItem(KEY) === '1')])
  const waiting = ref(null)
  const set = (on) => {
    localStorage.setItem(KEY, on ? '1' : '0')
    links.value = [link(on)]
  }
  return {
    links,
    waiting,
    load: async () => {},
    async start() {
      const mine = (waiting.value = { org, url: 'https://t.me/', until: Date.now() + 900_000 })
      await sleep(2500)
      if (waiting.value?.until !== mine.until) return
      waiting.value = null
      set(true)
    },
    cancel: () => (waiting.value = null),
    unlink: async () => set(false),
  }
}
