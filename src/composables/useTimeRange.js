import { computed, reactive } from 'vue'
import { t } from '@/i18n'

// Chart period: a ready one ("last 6 hours") or a custom one ("from – to").
// Shared by the screens that ask the hub for data.
const MIN = 60_000
const HOUR = 60 * MIN
const DAY = 24 * HOUR

export const RANGES = [
  { key: '1h', label: t('time.range.h1'), span: HOUR },
  { key: '6h', label: t('time.range.h6'), span: 6 * HOUR },
  { key: '24h', label: t('time.range.h24'), span: DAY },
  { key: '7d', label: t('time.range.d7'), span: 7 * DAY },
  { key: '30d', label: t('time.range.d30'), span: 30 * DAY },
]
export const REFRESH_MS = 15_000

// The step is chosen so that a chart has no more than this many points
const POINTS = 360
const STEPS = [15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400].map((s) => s * 1000)
export const stepOf = (span) => STEPS.find((s) => span / s <= POINTS) ?? Math.ceil(span / POINTS / DAY) * DAY

const state = reactive({
  key: '6h',
  from: 0,
  to: 0, // bounds of the custom period
  autoRefresh: true,
  now: Date.now(),
})

const live = computed(() => state.key !== 'custom')

/**
 * What to ask the hub. The bounds are multiples of the step: otherwise on each refresh
 * the points would fall on different moments and the chart would jitter.
 */
const range = computed(() => {
  const span = live.value ? RANGES.find((r) => r.key === state.key).span : state.to - state.from
  const step = stepOf(span)
  const to = Math.floor((live.value ? state.now : state.to) / step) * step
  const from = to - Math.max(1, Math.round(span / step)) * step
  return { id: `${from}-${to}-${step}`, from, to, step, live: live.value }
})

let timer = null
function ensureTimer() {
  timer ??= setInterval(() => {
    if (state.autoRefresh && live.value && !document.hidden) state.now = Date.now()
  }, REFRESH_MS)
}

export function useTimeRange() {
  ensureTimer()
  return {
    state,
    range,
    live,
    set(key) {
      if (!RANGES.some((r) => r.key === key)) return
      state.key = key
      state.now = Date.now()
    },
    /** A custom period; false if the bounds are swapped or too close */
    setCustom(from, to) {
      if (!(to - from >= MIN)) return false
      Object.assign(state, { key: 'custom', from, to })
      return true
    },
    refresh: () => (state.now = Date.now()),
    /** Period to the page address and back */
    toQuery: () => (live.value ? { p: state.key, from: undefined, to: undefined } : { p: undefined, from: String(state.from / 1000), to: String(state.to / 1000) }),
    fromQuery(q) {
      if (q.from && q.to) this.setCustom(q.from * 1000, q.to * 1000)
      else if (q.p) this.set(q.p)
    },
  }
}
