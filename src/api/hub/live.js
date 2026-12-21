// @ts-check
import { onScopeDispose, watch } from 'vue'
import { useAuth } from './auth'

// The hub tells open pages what has changed: one connection per tab.
// An event only says what to reread, so there is no need to catch up on missed ones.
const auth = useAuth()
/** @type {Set<(topic: string) => void>} */
const listeners = new Set()
/** @type {EventSource | null} */
let source = null
let fresh = true // the first event after the page opens means nothing new

function sync() {
  const slug = auth.org.value?.slug
  const url = listeners.size > 0 && !document.hidden && slug ? `/api/v1/orgs/${slug}/events` : ''
  if (source && source.url.endsWith(url) && url && source.readyState !== EventSource.CLOSED) return
  source?.close()
  source = null
  if (!url) return
  source = new EventSource(url) // reconnects by itself
  source.onmessage = (e) => {
    const { topic } = JSON.parse(e.data)
    if (!topic && fresh) return void (fresh = false)
    for (const fn of listeners) fn(topic)
  }
}
// A hidden tab keeps no connection: the browser limits their number
document.addEventListener('visibilitychange', sync)
watch(() => auth.org.value?.slug, () => ((fresh = true), sync()))

/** Calls fn when something from topics has changed (or could have), while the component is alive */
export function onChange(topics, fn) {
  let timer
  const listen = (topic) => {
    if (topic && !topics.includes(topic)) return
    clearTimeout(timer) // events come in bursts
    timer = setTimeout(fn, 300)
  }
  listeners.add(listen)
  sync()
  onScopeDispose(() => {
    clearTimeout(timer)
    listeners.delete(listen)
    sync()
  })
}
