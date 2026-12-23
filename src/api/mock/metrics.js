import { reactive, ref } from 'vue'
import { hostSeries, useTelemetry } from '@/composables/useTelemetry'
import { METRIC_CATALOG, catalogByName, labelValues, metricStore } from '@/data/metricsMock'
import './logResults' // log metrics create it
import { evaluate } from '@/lib/promql/evaluate'
import { unitOf } from '@/lib/promql/format'
import { PromqlError, parse } from '@/lib/promql/parse'
import { t } from '@/i18n'

// The same metrics as in hub/metrics.js, on demo data: the browser computes the queries itself
const DAY = 86_400_000

/** Demo telemetry for the period, in the form metricStore understands */
function telemetryAt({ id, from, to }) {
  const span = to - from
  const points = span > DAY ? 28 : 24
  const period = { key: id, points, step: span / (points - 1) / 60_000, cycles: span > DAY ? 1.5 : 1 }
  return { state: { period: id, anchor: new Date(to), series: hostSeries(period) }, period: { value: period } }
}

export function useMetrics() {
  const tel = useTelemetry()
  return {
    catalog: ref(METRIC_CATALOG),
    status: reactive({ ready: true, failed: '', truncated: false }),
    load: async () => {},
    initial: 'host_cpu_usage_percent',
    labelNames: async (metric) => catalogByName[metric]?.labels ?? [],
    labelValues: async (metric, label) => (catalogByName[metric] ? labelValues(tel, metric, label) : []),
    async check(expr) {
      try {
        parse(expr)
        return null
      } catch (e) {
        return { message: e.message, pos: e instanceof PromqlError ? e.pos : null }
      }
    },
    async run(expr, range) {
      const store = metricStore(telemetryAt(range))
      try {
        const ast = parse(expr)
        const res = evaluate(ast, store)
        return {
          times: store.times,
          stepMs: store.stepMs,
          unit: unitOf(ast),
          warnings: [...res.warnings],
          series: res.kind === 'scalar' ? [{ labels: {}, values: res.values }] : res.series,
        }
      } catch (e) {
        if (e instanceof PromqlError) throw Object.assign(e, { text: e.message, position: e.pos })
        throw new Error(t('metrics.runFailed', { msg: e.message }), { cause: e })
      }
    },
  }
}
