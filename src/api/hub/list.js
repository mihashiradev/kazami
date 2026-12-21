// @ts-check
import { effectScope, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { useAuth } from './auth'
import { onChange } from './live'
import { useTimeRange } from '@/composables/useTimeRange'

// Shared lists of the hub: loaded while at least one screen shows them. Reread together
// with the charts and at once when the hub reports a change.
const auth = useAuth()
const time = useTimeRange()
const FRESH_MS = 3000 // several parts of a screen open at once: one read is enough for all

/**
 * @template T
 * @param {string[]} topics what the hub reports when the list changes
 * @param {(slug: string) => Promise<T[]>} load
 */
export function useList(topics, load) {
  const items = shallowRef(/** @type {T[]} */ ([]))
  const ready = ref(false)
  const failed = ref('')
  let users = 0
  let round = 0
  let readAt = 0
  /** @type {import('vue').EffectScope | null} */
  let events = null
  async function read() {
    const mine = ++round
    const slug = auth.org.value?.slug
    if (!slug) return
    readAt = Date.now()
    try {
      const list = await load(slug)
      if (mine !== round || slug !== auth.org.value?.slug) return
      items.value = list
      ready.value = true
      failed.value = ''
    } catch (e) {
      if (mine === round) failed.value = e.text ?? String(e)
    }
  }
  watch(
    () => auth.org.value?.id,
    () => {
      round++
      items.value = []
      ready.value = false
      if (users) read()
    },
  )
  watch(() => time.state.now, () => users && read())
  return {
    items, ready, failed, read,
    /** Keeps the list loaded while the component is alive */
    use() {
      if (!users++) {
        events = effectScope(true)
        events.run(() => onChange(topics, read))
      }
      onScopeDispose(() => {
        if (!--users) events?.stop()
      })
      if (Date.now() - readAt > FRESH_MS) read()
    },
  }
}

/**
 * A long list in pages, new entries on top.
 * @param {() => string} key what the contents depend on; empty — too early to ask
 * @param {string[]} topics
 * @param {(cursor: string) => Promise<{ items: any[], nextCursor: string }>} load
 */
export function usePages(key, topics, load) {
  const items = shallowRef(/** @type {any[]} */ ([]))
  const next = ref('')
  const ready = ref(false)
  const busy = ref(false)
  const failed = ref('')
  let round = 0
  async function read(fresh = false) {
    const mine = ++round
    if (fresh) (items.value = []), (next.value = ''), (ready.value = false)
    if (!key()) return
    try {
      const page = await load('')
      if (mine !== round) return
      // Already loaded older pages stay if the new one reaches them
      const last = page.items.at(-1)?.id
      const joint = last && page.nextCursor ? items.value.findIndex((x) => x.id === last) : -1
      if (joint >= 0) items.value = [...page.items, ...items.value.slice(joint + 1)]
      else (items.value = page.items), (next.value = page.nextCursor)
      ready.value = true
      failed.value = ''
    } catch (e) {
      if (mine === round) failed.value = e.text ?? String(e)
    }
  }
  async function more() {
    if (!next.value || busy.value) return
    const mine = round
    busy.value = true
    try {
      const page = await load(next.value)
      if (mine === round) (items.value = [...items.value, ...page.items]), (next.value = page.nextCursor)
    } catch (e) {
      if (mine === round) failed.value = e.text ?? String(e)
    } finally {
      busy.value = false
    }
  }
  watch([key, () => auth.org.value?.id], () => read(true), { immediate: true })
  watch(() => time.state.now, () => read())
  onChange(topics, () => read())
  onScopeDispose(() => round++)
  return { items, next, ready, busy, failed, more }
}
