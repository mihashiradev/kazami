// Time zones to choose from in the settings: IANA name and current offset
import { localeTag } from '@/i18n'

export const TIMEZONES = ['Europe/Kaliningrad', 'Europe/Moscow', 'Europe/Samara', 'Asia/Yekaterinburg', 'Asia/Novosibirsk', 'Asia/Vladivostok', 'Europe/Berlin', 'Europe/London', 'UTC']

export const tzOffset = (tz) =>
  new Intl.DateTimeFormat(localeTag(), { timeZone: tz, timeZoneName: 'shortOffset' }).formatToParts(new Date()).find((p) => p.type === 'timeZoneName')?.value

export const tzLabel = (tz) => `${tz.replace('_', ' ')} · ${tzOffset(tz)}`
export const tzOptions = () => TIMEZONES.map((tz) => ({ value: tz, label: tzLabel(tz) }))
