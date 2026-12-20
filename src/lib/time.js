// Time in the interface: short, in the interface language
import { localeTag } from '@/i18n'

const opts = (sec) => ({ hour: '2-digit', minute: '2-digit', ...(sec ? { second: '2-digit' } : {}) })

/** 14:05 */
export const clock = (ms) => new Date(ms).toLocaleTimeString(localeTag(), opts(false))

/** 14:05:31 */
export const clockSec = (ms) => new Date(ms).toLocaleTimeString(localeTag(), opts(true))

/** Dec 19 */
export const dayShort = (ms) => new Date(ms).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short' })

/** Time with the day, if the moment is not today: "Dec 18, 23:40" */
export function stamp(ms, { sec = false, now = Date.now() } = {}) {
  const sameDay = new Date(ms).toDateString() === new Date(now).toDateString()
  const time = sec ? clockSec(ms) : clock(ms)
  return sameDay ? time : `${dayShort(ms)} ${time}`
}
