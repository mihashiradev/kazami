// @ts-check
import { onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { useMetrics } from './metrics'
import { useTimeRange } from '@/composables/useTimeRange'

// Page charts from the hub's ready-made queries (presets): pages, dashboards and alerts count the same way
const auth = useAuth()
const metrics = useMetrics()
const { range } = useTimeRange()

/** @type {Promise<Record<string, { expr: string, legend: string }>> | null} */
let presets = null
function loadPresets() {
  presets ??= api('get', '/orgs/{org}/presets', { params: { org: auth.org.value?.slug ?? '' } }).then(
    ({ items }) => Object.fromEntries(items.map((p) => [p.id, p])),
    (e) => {
      presets = null // ask again next time
      throw e
    },
  )
  return presets
}

const MIN_WINDOW = 60 // four agent points: rate() still works when one or two are lost

/**
 * Chart series for the selected period.
 * @param {() => (Record<string, string> | null)} labels labels that select the series; null — too early to ask
 * @param {string[]} ids presets
 */
export function usePresetCharts(labels, ids) {
  // { times, byId: { preset: { legend key: values } } }
  const data = shallowRef({ times: /** @type {number[]} */ ([]), byId: /** @type {Record<string, Record<string, (number | null)[]>>} */ ({}) })
  const failed = ref('')
  /** @type {AbortController | null} */
  let abort = null

  async function load() {
    const filter = labels()
    if (!filter) return
    abort?.abort()
    const mine = (abort = new AbortController())
    const at = range.value
    const text = Object.entries(filter).map(([name, v]) => `${name}=${JSON.stringify(v)}`).join(',')
    const window = `${Math.max(MIN_WINDOW, at.step / 1000)}s`
    try {
      const known = await loadPresets()
      const found = await Promise.all(
        ids.map(async (id) => {
          const { expr, legend } = known[id]
          const { series } = await metrics.run(expr.replaceAll('$filter', text).replaceAll('$window', window), at, mine.signal)
          return [id, Object.fromEntries(series.map((s) => [legend ? s.labels[legend] : '', s.values]))]
        }),
      )
      if (mine.signal.aborted) return
      const points = Math.round((at.to - at.from) / at.step) + 1
      data.value = { times: Array.from({ length: points }, (_, i) => at.from + i * at.step), byId: Object.fromEntries(found) }
      failed.value = ''
    } catch (e) {
      if (!mine.signal.aborted) failed.value = e.text ?? String(e)
    }
  }
  watch([() => JSON.stringify(labels()), () => range.value.id], load, { immediate: true })
  onScopeDispose(() => abort?.abort())
  return { data, failed }
}
