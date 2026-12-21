// @ts-check
import { ref, watch } from 'vue'

// Settings save themselves: the form edits state, and only what changed is sent here.
const DELAY = 500
const clone = (v) => JSON.parse(JSON.stringify(v))
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b)

/** When the hub last accepted a change — for the "Saved" mark */
export const savedAt = ref(/** @type {number | null} */ (null))

/**
 * @param {Record<string, any>} state form fields (reactive)
 * @param {(patch: Record<string, any>) => Promise<unknown>} send
 * @param {{ valid?: (key: string, value: any) => boolean, undo?: string[] }} [options]
 *   valid — do not send an unfinished value; undo — fields to restore if the hub refuses
 */
export function useAutosave(state, send, { valid = () => true, undo = [] } = {}) {
  /** @type {Record<string, any>} */
  let saved = clone(state)
  let queue = Promise.resolve()
  let busy = false
  let undone = false // the values were put back automatically, so the error stays on screen
  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let timer
  const errors = ref(/** @type {Record<string, string>} */ ({}))
  const error = ref('')

  function changes() {
    const keys = Object.keys(saved).filter((k) => !same(state[k], saved[k]) && valid(k, state[k]))
    return Object.fromEntries(keys.map((k) => [k, clone(state[k])]))
  }

  async function push() {
    const patch = changes()
    if (!Object.keys(patch).length) {
      if (!undone) (errors.value = {}), (error.value = '')
      undone = false
      return
    }
    busy = true
    try {
      await send(patch)
      Object.assign(saved, patch)
      errors.value = {}
      error.value = ''
      savedAt.value = Date.now()
    } catch (e) {
      errors.value = e.fields ?? {}
      error.value = e.text ?? String(e)
      for (const k of undo) if (k in patch) (state[k] = clone(saved[k])), (undone = true)
    } finally {
      busy = false
    }
  }

  function flush() {
    clearTimeout(timer)
    return (queue = queue.then(push))
  }

  watch(state, () => {
    clearTimeout(timer)
    timer = setTimeout(flush, DELAY)
  })

  return {
    errors,
    error,
    flush,
    /** Values from the hub: show them and treat them as saved */
    reset(values) {
      clearTimeout(timer)
      undone = busy
      saved = clone(values)
      Object.assign(state, clone(values))
    },
  }
}
