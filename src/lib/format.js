import { localeTag, t } from '@/i18n'

const formatters = new Map()

export function num(value, decimals = 0) {
  if (value == null || Number.isNaN(value)) return '—'
  if (!formatters.has(decimals)) {
    formatters.set(
      decimals,
      new Intl.NumberFormat(localeTag(), { minimumFractionDigits: decimals, maximumFractionDigits: decimals }),
    )
  }
  return formatters.get(decimals).format(value)
}

export function metricValue(value, metric) {
  return num(value, metric.decimals)
}

export function withUnit(value, metric) {
  const v = metricValue(value, metric)
  return metric.unit ? `${v} ${metric.unit}` : v
}

/**
 * Deprecated: the forms are Russian only. In new code use t('<section>.<key>', n) with 'one | few | many'.
 * plural(5, ['one', 'few', 'many']) → 'many'
 */
export function plural(n, forms) {
  const a = Math.abs(n) % 100
  const b = a % 10
  if (a > 10 && a < 20) return forms[2]
  if (b > 1 && b < 5) return forms[1]
  if (b === 1) return forms[0]
  return forms[2]
}

export function timeAgo(minutes) {
  if (minutes < 1) return t('format.justNow')
  if (minutes < 60) return t('format.minAgo', { n: minutes })
  const h = Math.floor(minutes / 60)
  if (h < 24) return t('format.hAgo', { n: h })
  return t('format.dAgo', { n: Math.floor(h / 24) })
}

/** "5 min ago" from the event time in milliseconds */
export const agoText = (ms) => timeAgo(Math.max(0, Math.floor((Date.now() - ms) / 60000)))

export function mean(values) {
  const v = values.filter((x) => x != null)
  return v.length ? v.reduce((a, b) => a + b, 0) / v.length : null
}

export function lastValue(values) {
  for (let i = values.length - 1; i >= 0; i--) if (values[i] != null) return values[i]
  return null
}

/** Normalization for search: letter case and "ё". The string length is kept. */
export function normalize(text) {
  return String(text).toLowerCase().replace(/ё/g, 'е')
}

/** A short duration: 45 min, 6 h, 12 d */
export function duration(minutes) {
  if (minutes == null) return '—'
  if (minutes < 60) return t('format.min', { n: Math.max(1, Math.round(minutes)) })
  const h = Math.floor(minutes / 60)
  if (h < 48) return t('format.h', { n: h })
  return t('format.d', { n: Math.floor(h / 24) })
}

/** Bytes → "512 MB"; used but less than a megabyte is "1 MB" */
export const bytesText = (bytes) => bytesMb(bytes && Math.max(1, bytes / 1024 ** 2))

/** Megabytes → "512 MB" or "1.5 GB" */
export function bytesMb(mb) {
  if (mb == null) return '—'
  return mb >= 1024 ? t('format.gb', { n: num(mb / 1024, mb >= 10240 ? 0 : 1) }) : t('format.mb', { n: num(mb) })
}
