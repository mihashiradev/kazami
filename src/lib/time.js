// Time in the interface: short, in the interface language
import { shallowReactive } from 'vue'
import { localeTag } from '@/i18n'

// Time zone and clock format from the profile or organization; until they exist, as in the browser
const view = shallowReactive({ timeZone: undefined, hour12: undefined })
export const setTimeView = ({ timeZone, hour12 }) => Object.assign(view, { timeZone, hour12 })

const opts = (sec) => ({ hour: '2-digit', minute: '2-digit', ...(sec ? { second: '2-digit' } : {}), ...view })

/** 14:05 */
export const clock = (ms) => new Date(ms).toLocaleTimeString(localeTag(), opts(false))

/** 14:05:31 */
export const clockSec = (ms) => new Date(ms).toLocaleTimeString(localeTag(), opts(true))

const pad = (n) => String(n).padStart(2, '0')

/** How many ms local time is ahead of UTC at this moment */
function offsetAt(ms) {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: view.timeZone, hourCycle: 'h23',
    year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric',
  }).formatToParts(ms)
  const at = (type) => Number(parts.find((p) => p.type === type).value)
  return Date.UTC(at('year'), at('month') - 1, at('day'), at('hour'), at('minute'), at('second')) - Math.floor(ms / 1000) * 1000
}

/** How many minutes local time is ahead of UTC */
export const utcOffset = (ms = Date.now()) => Math.round(offsetAt(ms) / 60_000)

/** A moment for <input type="datetime-local"> in the interface time zone */
export function toInput(ms) {
  const d = new Date(ms + offsetAt(ms))
  return `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}T${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`
}

/** And back; NaN if the field is not filled in */
export function fromInput(text) {
  const wall = Date.parse(`${text}Z`)
  if (Number.isNaN(wall)) return NaN
  // The second pass is for dates near a clock change
  return wall - offsetAt(wall - offsetAt(wall))
}

/** Dec 19 */
export const dayShort = (ms) => new Date(ms).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', timeZone: view.timeZone })

/** Dec 19, 2026 */
export const dayYear = (ms) => new Date(ms).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric', timeZone: view.timeZone })

/** Short capitalized weekday: Mon */
export const weekday = (ms) => {
  const s = new Date(ms).toLocaleDateString(localeTag(), { weekday: 'short', timeZone: view.timeZone }).replace(/\.$/, '')
  return s.charAt(0).toUpperCase() + s.slice(1)
}

/** Axis labels: time up to a day and a half, then the day */
export const axisLabels = (times) => times.map(times.at(-1) - times[0] > 36 * 3_600_000 ? dayShort : clock)

const TICKS = [1, 2, 5, 10, 15, 30, 60, 120, 180, 240, 360, 720, 1440, 2880, 10080].map((m) => m * 60_000)
/** Round axis ticks: 14:00, 15:00… No more than max; day ticks are labeled with the day */
export function roundTimes(from, to, max) {
  const step = TICKS.find((x) => (to - from) / x <= max) ?? TICKS.at(-1)
  const shift = offsetAt(from)
  const out = []
  for (let ms = Math.ceil((from + shift) / step) * step - shift; ms <= to; ms += step) out.push({ ms, text: step >= 86_400_000 ? dayShort(ms) : clock(ms) })
  return out
}

/** Time with the day, if the moment is not today: "Dec 18, 23:40" */
export function stamp(ms, { sec = false, now = Date.now() } = {}) {
  const day = (x) => new Date(x).toLocaleDateString('en-CA', { timeZone: view.timeZone })
  const sameDay = day(ms) === day(now)
  const time = sec ? clockSec(ms) : clock(ms)
  return sameDay ? time : `${dayShort(ms)} ${time}`
}

export const sleep = (ms) => new Promise((done) => setTimeout(done, ms))
