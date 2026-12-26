// @ts-check
import { onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'

const auth = useAuth()
const TYPING_MS = 250 // do not ask the hub while a selection is being dragged

/**
 * Who loaded the host.
 * @param {() => ({ host: string, container?: string, from: number, to: number } | null)} what about whom and for what time; null — too early to ask
 */
export function useProcesses(what) {
  const items = shallowRef(/** @type {any[]} */ ([]))
  const state = ref('on')
  const ready = ref(false)
  const busy = ref(false)
  const failed = ref('')
  let stop = new AbortController()
  let timer
  watch(
    () => JSON.stringify(what()),
    (text) => {
      clearTimeout(timer)
      stop.abort()
      const { signal } = (stop = new AbortController())
      const asked = text && JSON.parse(text)
      if (!asked) return
      const { host, container, from, to } = asked
      const read = async () => {
        busy.value = true
        try {
          const res = await api('get', '/orgs/{org}/hosts/{id}/processes', {
            params: { org: auth.org.value?.slug ?? '', id: host },
            query: { container, from: String(from / 1000), to: String(to / 1000) },
            signal,
          })
          if (signal.aborted) return
          items.value = res.items
          state.value = res.state
          failed.value = ''
          ready.value = true
        } catch (e) {
          if (!signal.aborted) failed.value = e.text ?? String(e)
        } finally {
          if (!signal.aborted) busy.value = false
        }
      }
      if (ready.value) timer = setTimeout(read, TYPING_MS)
      else read()
    },
    { immediate: true },
  )
  onScopeDispose(() => {
    clearTimeout(timer)
    stop.abort()
  })
  return { ready, busy, failed, state, items }
}
