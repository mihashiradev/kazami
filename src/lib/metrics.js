// Host metrics, their thresholds and levels: one rule for charts, lists and value highlighting.
import { t } from '@/i18n'

// limits are the warning and critical thresholds; for load they depend on the number of host cores
export const HOST_METRICS = [
  { key: 'cpu', label: 'CPU', unit: '%', decimals: 1, max: 100, limits: { warn: 75, crit: 90 } },
  { key: 'mem', label: t('metrics.host.mem'), unit: '%', decimals: 1, max: 100, limits: { warn: 80, crit: 90 } },
  { key: 'disk', label: t('metrics.host.disk'), unit: '%', decimals: 1, max: 100, limits: { warn: 80, crit: 90 } },
  { key: 'net', label: t('metrics.host.net'), unit: t('metrics.host.mbps'), decimals: 0, limits: null },
  { key: 'load', label: 'Load avg', unit: '', decimals: 2, limits: 'cores' },
  { key: 'temp', label: t('metrics.host.temp'), unit: '°C', decimals: 0, limits: { warn: 70, crit: 80 } },
]
export const metricInfo = (key) => HOST_METRICS.find((m) => m.key === key) ?? HOST_METRICS[0]

/** { warn, crit } for a metric on a particular host, or null if there are no thresholds. */
export function limitsFor(metric, host) {
  if (metric.limits === 'cores') return host ? { warn: host.cores * 0.75, crit: host.cores } : null
  return metric.limits ?? null
}

/** ok | warn | crit */
export function levelOf(value, metric, host) {
  const limits = limitsFor(metric, host)
  if (value == null || !limits) return 'ok'
  if (value >= limits.crit) return 'crit'
  if (value >= limits.warn) return 'warn'
  return 'ok'
}
