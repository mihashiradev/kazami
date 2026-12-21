import { shallowReactive } from 'vue'
import { useMetrics } from '@backend/metrics'

// Metric labels and their values: asked once and kept while the component is alive.
// These are hints, so a hub failure is not shown, we try again on the next access.
export function useLabels() {
  const { labelNames, labelValues } = useMetrics()
  const known = shallowReactive(new Map())
  const loading = new Map()

  function load(key, ask) {
    if (known.has(key)) return
    if (!loading.has(key)) {
      const done = ask()
        .then((list) => known.set(key, list), () => {})
        .finally(() => loading.delete(key))
      loading.set(key, done)
    }
    return loading.get(key)
  }

  const valuesKey = (metric, label) => `${label} ${metric}`
  return {
    names: (metric) => known.get(metric) ?? [],
    values: (metric, label) => known.get(valuesKey(metric, label)) ?? [],
    loadNames: (metric) => load(metric, () => labelNames(metric)),
    loadValues: (metric, label) => load(valuesKey(metric, label), () => labelValues(metric, label)),
  }
}
