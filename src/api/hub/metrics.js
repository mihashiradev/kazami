// @ts-check
import { reactive, ref, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { selector } from '@/lib/promql/format'
import { t, te } from '@/i18n'

// Hub metrics: catalog, labels and PromQL queries
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const seconds = (ms) => String(ms / 1000)

const catalog = ref(/** @type {any[]} */ ([]))
const status = reactive({ ready: false, failed: '', truncated: false })

const KNOWN = { host: 'hosts', container: 'containers', log: 'logs' }
/** Agent metrics go by section, the rest by the first word of the name: node_*, go_*… */
const groupOf = (name) => {
  const word = name.split(/[_:]/)[0]
  return KNOWN[word] ? t(`metrics.group.${KNOWN[word]}`) : `${word}_*`
}

async function load() {
  try {
    const { items, truncated } = await api('get', '/orgs/{org}/metrics/catalog', { params: { org: org() } })
    catalog.value = items.map((m) => ({ ...m, group: groupOf(m.name), help: te(`metrics.catalog.${m.name}`) ? t(`metrics.catalog.${m.name}`) : m.help }))
    Object.assign(status, { ready: true, failed: '', truncated })
  } catch (e) {
    status.failed = e.text ?? String(e)
  }
}
watch(
  () => auth.org.value?.id,
  () => ((catalog.value = []), Object.assign(status, { ready: false, failed: '', truncated: false })),
)

const WARNINGS = {
  windowSmall: () => t('metrics.warn.windowSmall'),
  noMatch: (detail) => t('metrics.warn.noMatch', { selector: detail }),
  downsampled: () => t('metrics.warn.downsampled'),
  projectUnavailable: (detail) => t('metrics.warn.projectUnavailable', { name: detail }),
}

/** Series values on a common time grid; gaps and infinities are null */
function onGrid(values, { from, step }, points) {
  const out = Array(points).fill(null)
  for (const [at, text] of values) {
    const v = Number(text)
    if (Number.isFinite(v)) out[Math.round((at * 1000 - from) / step)] = v
  }
  return out
}

/** Series from the hub response to a query over a period */
export function answerOf(res, range) {
  const points = Math.round((range.to - range.from) / range.step) + 1
  return {
    times: Array.from({ length: points }, (_, i) => range.from + i * range.step),
    stepMs: range.step,
    unit: res.kazami.unit,
    warnings: [...res.kazami.warnings.map((w) => WARNINGS[w.code]?.(w.detail) ?? w.code), ...(res.warnings ?? [])],
    series: res.data.result.map((s) => ({ labels: s.metric, values: onGrid(s.values, range, points) })),
  }
}

export function useMetrics() {
  return {
    catalog,
    status,
    load,
    /** Which query to open the page with */
    initial: '',

    /** @returns {Promise<string[]>} */
    async labelNames(metric) {
      const { data } = await api('get', '/orgs/{org}/prom/api/v1/labels', { params: { org: org() }, query: { 'match[]': [selector(metric)] } })
      return data.filter((l) => l !== '__name__')
    },
    /** @returns {Promise<string[]>} */
    async labelValues(metric, label) {
      const { data } = await api('get', '/orgs/{org}/prom/api/v1/label/{name}/values', { params: { org: org(), name: label }, query: { 'match[]': [selector(metric)], limit: 1000 } })
      return data
    },

    /** Error in the query text: { message, pos } or null */
    async check(expr) {
      try {
        await api('get', '/orgs/{org}/prom/api/v1/parse_query', { params: { org: org() }, query: { query: expr } })
        return null
      } catch (e) {
        return { message: e.text ?? String(e), pos: e.position ?? null }
      }
    },
    /** Series over a period; a refusal is an exception with the error text and position */
    async run(expr, range, signal) {
      const res = await api('get', '/orgs/{org}/prom/api/v1/query_range', {
        params: { org: org() },
        query: { query: expr, start: seconds(range.from), end: seconds(range.to), step: seconds(range.step) },
        signal,
      })
      return answerOf(res, range)
    },
  }
}
