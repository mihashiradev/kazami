// @ts-check
import { onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { useMetrics } from './metrics'
import { useTimeRange } from '@/composables/useTimeRange'
import { lookBack } from '@/lib/lanes'
import { BUCKETS } from '@/lib/logFields'

// Page charts from the hub's ready-made queries (presets): pages, dashboards and alerts count the same way
const auth = useAuth()
const metrics = useMetrics()
const { range } = useTimeRange()

/** @typedef {Record<string, Record<string, (number | null)[]>>} Rows */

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
 * @param {string[]} [compare] which of them to also ask for yesterday (for last week if the period is longer than a day)
 */
export function usePresetCharts(labels, ids, compare = []) {
  // byId: { preset: { legend key: values } }, before — the same for the previous time
  const data = shallowRef({ times: /** @type {number[]} */ ([]), byId: /** @type {Rows} */ ({}), before: /** @type {Rows} */ ({}) })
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
      const read = (list, when) =>
        Promise.all(
          list.map(async (id) => {
            const { expr, legend } = known[id]
            const { series } = await metrics.run(expr.replaceAll('$filter', text).replaceAll('$window', window), when, mine.signal)
            return [id, Object.fromEntries(series.map((s) => [legend ? s.labels[legend] : '', s.values]))]
          }),
        ).then(Object.fromEntries)
      const shift = lookBack(at.to - at.from)
      const [byId, before] = await Promise.all([
        read(ids, at),
        // The page is still useful without the comparison, so its failure is not an error
        read(compare, { ...at, from: at.from - shift, to: at.to - shift }).catch(() => ({})),
      ])
      if (mine.signal.aborted) return
      const points = Math.round((at.to - at.from) / at.step) + 1
      data.value = { times: Array.from({ length: points }, (_, i) => at.from + i * at.step), byId, before }
      failed.value = ''
    } catch (e) {
      if (!mine.signal.aborted) failed.value = e.text ?? String(e)
    }
  }
  watch([() => JSON.stringify(labels()), () => range.value.id], load, { immediate: true })
  onScopeDispose(() => abort?.abort())
  return { data, failed }
}

/**
 * How many log lines arrived during the period, per bar: [[errors, warnings, info, debug], …].
 * null — there are no lines or they may not be viewed: then the page has no log lane.
 * @param {() => (Record<string, string[]> | null)} filter search filters; null — too early to ask
 */
export function useLogBars(filter) {
  const bars = shallowRef(/** @type {number[][] | null} */ (null))
  /** @type {AbortController | null} */
  let abort = null
  async function load() {
    const where = filter()
    abort?.abort()
    if (!where) return
    const { signal } = (abort = new AbortController())
    const { from, to } = range.value
    try {
      const { counts } = await api('post', '/orgs/{org}/logs/histogram', {
        params: { org: auth.org.value?.slug ?? '' },
        body: { ...where, from: new Date(from).toISOString(), to: new Date(to).toISOString(), buckets: BUCKETS },
        signal,
      })
      if (!signal.aborted) bars.value = counts.some((c) => c.some(Boolean)) ? counts : null
    } catch {
      if (!signal.aborted) bars.value = null
    }
  }
  watch([() => JSON.stringify(filter()), () => range.value.id], load, { immediate: true })
  onScopeDispose(() => abort?.abort())
  return bars
}
