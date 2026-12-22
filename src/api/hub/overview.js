// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { alertList, mayAnywhere } from './alertList'
import { useAuth } from './auth'
import { INSTANCE } from './instance'
import { useMetrics } from './metrics'
import { useTimeRange } from '@/composables/useTimeRange'

// What "Overview" lacks in the shared lists: host metric series, log errors and the hub itself
const auth = useAuth()
const metrics = useMetrics()
const time = useTimeRange()

// A host moved to another project has two series: max by (host) merges them into one.
// The same figures as in the host rows: disk is the fullest partition, network is receive and transmit, Mbit/s
const EXPR = {
  cpu: (f) => `max by (host) (host_cpu_usage_percent{${f}})`,
  mem: (f) => `max by (host) (host_memory_usage_percent{${f}})`,
  disk: (f) => `max by (host) (host_disk_usage_percent{${f}})`,
  load: (f) => `max by (host) (host_load1{${f}})`,
  temp: (f) => `max by (host) (host_temperature_celsius{${[f, 'sensor="package"'].filter(Boolean).join(',')}})`,
  net: (f, w) => `(sum by (host) (rate(host_network_receive_bytes_total{${f}}[${w}])) + sum by (host) (rate(host_network_transmit_bytes_total{${f}}[${w}]))) * 8 / 1e6`,
}
const COARSE_POINTS = 32
const MIN_WINDOW_S = 60
const quote = (name) => name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/** The charts period, with a coarse step for small charts */
function gridOf(coarse) {
  const { from, to, step } = time.range.value
  if (!coarse) return { from, to, step }
  const wide = Math.max(step, Math.ceil((to - from) / COARSE_POINTS / step) * step)
  const end = Math.floor(to / wide) * wide
  return { from: end - COARSE_POINTS * wide, to: end, step: wide }
}

/**
 * Series of one figure per host for the selected period.
 * past means a custom period: the last point of a series is no longer the current value.
 * @param {() => ({ metric: string, hosts?: string[], coarse?: boolean } | null)} ask without hosts — the whole fleet
 */
export function useHostSeries(ask) {
  const data = shallowRef({ metric: '', past: false, times: /** @type {number[]} */ ([]), byHost: /** @type {Record<string, (number | null)[]>} */ ({}) })
  const failed = ref('')
  /** @type {AbortController | null} */
  let abort = null
  watch(
    () => {
      const q = ask()
      return JSON.stringify(q && { ...q, grid: gridOf(q.coarse), past: !time.range.value.live, org: auth.org.value?.id })
    },
    async (key) => {
      abort?.abort()
      const q = JSON.parse(key)
      if (!q || q.hosts?.length === 0) return
      const mine = (abort = new AbortController())
      const filter = q.hosts ? `host=~${JSON.stringify(q.hosts.map(quote).join('|'))}` : ''
      const window = `${Math.max(MIN_WINDOW_S, q.grid.step / 1000)}s`
      try {
        const res = await metrics.run(EXPR[q.metric](filter, window), q.grid, mine.signal)
        if (mine.signal.aborted) return
        data.value = { metric: q.metric, past: q.past, times: res.times, byHost: Object.fromEntries(res.series.map((s) => [s.labels.host, s.values])) }
        failed.value = ''
      } catch (e) {
        if (!mine.signal.aborted) failed.value = e.text ?? String(e)
      }
    },
    { immediate: true },
  )
  onScopeDispose(() => abort?.abort())
  return { data, failed }
}

const HOUR = 3_600_000
const TOP = 4
/** Log errors in the last hour: how many, the change from the previous hour in percent and where most come from */
export function useLogErrors() {
  const visible = computed(() => mayAnywhere('telemetry', 'read'))
  const data = shallowRef({ errors: /** @type {number | null} */ (null), delta: /** @type {number | null} */ (null), top: /** @type {{ key: string, label: string, n: number, query: Record<string, string> }[]} */ ([]) })
  const failed = ref('')
  let round = 0
  async function load() {
    const mine = ++round
    const slug = auth.org.value?.slug
    if (!slug || !visible.value) return
    const end = time.state.now
    const count = (from, to) =>
      api('post', '/orgs/{org}/logs/facets', { params: { org: slug }, body: { level: ['error'], from: new Date(from).toISOString(), to: new Date(to - 1).toISOString() } })
    const errorsOf = (f) => f.level.values.find((v) => v.value === 'error')?.count ?? 0
    try {
      const [now, before] = await Promise.all([count(end - HOUR, end), count(end - 2 * HOUR, end - HOUR)])
      if (mine !== round) return
      const [errors, past] = [errorsOf(now), errorsOf(before)]
      data.value = {
        errors,
        delta: past ? ((errors - past) / past) * 100 : null,
        top: now.name.values.filter((v) => v.value).slice(0, TOP).map((v) => ({ key: v.value, label: v.value, n: v.count, query: { name: v.value } })),
      }
      failed.value = ''
    } catch (e) {
      if (mine === round) failed.value = e.text ?? String(e)
    }
  }
  watch([() => time.state.now, () => auth.org.value?.id, visible], load, { immediate: true })
  onScopeDispose(() => round++)
  return { visible, data, failed }
}

/** The hub is healthy if its own alerts are quiet: disk space, rule evaluation, delivery */
export const useHubState = () => computed(() => ({ healthy: !alertList.items.value.some((a) => a.rule.startsWith('hub-') && a.status !== 'pending'), note: INSTANCE.version }))
