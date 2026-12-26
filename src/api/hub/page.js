// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { useAuth } from './auth'
import { onChange } from './live'
import { useTimeRange } from '@/composables/useTimeRange'
import { stamp } from '@/lib/time'

// Common to the host, container and service pages: loading, point times and preset series
const auth = useAuth()
const time = useTimeRange()

/** Times of chart points: labels, the highlighted window and zooming to it */
export function usePoints(data) {
  const times = computed(() => data.value.times)
  return {
    tips: computed(() => times.value.map((ms) => stamp(ms))),
    timeAt: (i) => times.value[i],
    period: computed(() => time.range.value.id),
    zoom: (from, to) => time.setCustom(from, to),
    logs: true,
    live: computed(() => time.state.autoRefresh),
  }
}

/** Page data: reread together with the charts and on hub events */
export function usePage(key, topics, read) {
  const data = shallowRef(/** @type {any} */ (null))
  const state = ref('loading') // loading | ready | missing
  const failed = ref('')
  let round = 0
  async function load() {
    const mine = ++round
    if (!auth.org.value) return
    try {
      const found = await read()
      if (mine !== round) return
      data.value = found
      state.value = 'ready'
      failed.value = ''
    } catch (e) {
      if (mine !== round) return
      if (e.status === 404) (data.value = null), (state.value = 'missing')
      else failed.value = e.text ?? String(e)
    }
  }
  watch([key, () => auth.org.value?.id], () => ((data.value = null), (state.value = 'loading'), load()), { immediate: true })
  watch(() => time.state.now, load)
  onChange(topics, load)
  onScopeDispose(() => round++)
  return { data, state, failed, load }
}

export const MB = 1024 ** 2
const scaled = (values, scale) => (scale === 1 ? values : values.map((v) => (v == null ? null : v / scale)))

/**
 * Series of a preset for a chart.
 * @param {Record<string, any>} rows series by legend key
 * @param {{ scale?: number, order?: string[], name?: (key: string) => string }} [how]
 */
export function seriesOf(rows = {}, { scale = 1, order, name = (k) => k } = {}) {
  const keys = order ? order.filter((k) => rows[k]) : Object.keys(rows).sort()
  return keys.map((k) => ({ name: name(k), values: scaled(rows[k], scale) }))
}

/** The previous time as one line: the sum of series or one of them; undefined — there was no data then */
export function prevOf(rows = {}, { scale = 1, key = '' } = {}) {
  const lists = key ? [rows[key]].filter(Boolean) : Object.values(rows)
  if (!lists.some((l) => l.some((v) => v != null))) return undefined
  return scaled(lists[0].map((_, i) => (lists.every((l) => l[i] == null) ? null : lists.reduce((n, l) => n + (l[i] ?? 0), 0))), scale)
}
