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

/** Dec 19 */
export const dayShort = (ms) => new Date(ms).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', timeZone: view.timeZone })

/** Time with the day, if the moment is not today: "Dec 18, 23:40" */
export function stamp(ms, { sec = false, now = Date.now() } = {}) {
  const day = (x) => new Date(x).toLocaleDateString('en-CA', { timeZone: view.timeZone })
  const sameDay = day(ms) === day(now)
  const time = sec ? clockSec(ms) : clock(ms)
  return sameDay ? time : `${dayShort(ms)} ${time}`
}
