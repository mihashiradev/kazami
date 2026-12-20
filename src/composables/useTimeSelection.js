import { inject, provide, ref } from 'vue'

// The selected time window on the page's charts: { a, b } — point indexes.
// Shared by all charts, like the cursor: select on CPU and the window is visible on memory too.
const KEY = Symbol('time-selection')

export function provideTimeSelection() {
  const range = ref(null)
  provide(KEY, range)
  return range
}

/** null if the page does not support selection, then charts do not offer it */
export function useTimeSelection() {
  return inject(KEY, null)
}
