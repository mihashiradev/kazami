// Metric thresholds and levels: one rule for charts, lists and value highlighting.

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
