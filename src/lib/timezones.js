// Time zones to choose from in the settings: IANA name and current offset
import { localeTag } from '@/i18n'

const COMMON = ['Europe/Kyiv', 'Europe/Kaliningrad', 'Europe/Moscow', 'Europe/Samara', 'Asia/Yekaterinburg', 'Asia/Novosibirsk', 'Asia/Vladivostok', 'Europe/Berlin', 'Europe/London', 'UTC']

// This browser's zone is always in the list. Browsers name Kyiv differently
const here = Intl.DateTimeFormat().resolvedOptions().timeZone.replace('Europe/Kiev', 'Europe/Kyiv')
export const localTz = here || 'UTC'
export const TIMEZONES = [...new Set([localTz, ...COMMON])]

export const tzOffset = (tz) =>
  new Intl.DateTimeFormat(localeTag(), { timeZone: tz, timeZoneName: 'shortOffset' }).formatToParts(new Date()).find((p) => p.type === 'timeZoneName')?.value

export const tzLabel = (tz) => `${tz.replace('_', ' ')} · ${tzOffset(tz)}`
/** also: the already selected zone, it may have come from another device */
export const tzOptions = (also) =>
  [...new Set([...TIMEZONES, ...(also && also !== 'org' ? [also] : [])])].map((tz) => ({ value: tz, label: tzLabel(tz) }))
