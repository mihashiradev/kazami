import { inject, provide, ref } from 'vue'

// A shared cursor for the page's charts: hover one and the point in time
// is highlighted on all of them (like the shared crosshair in Grafana).
const KEY = Symbol('crosshair')

export function provideCrosshair() {
  const index = ref(null)
  provide(KEY, index)
  return index
}

export function useCrosshair() {
  return inject(KEY, null) ?? ref(null)
}
