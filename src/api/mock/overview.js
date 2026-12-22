import { computed, ref } from 'vue'
import { useTelemetry } from '@/composables/useTelemetry'
import { HUB } from '@/data/mock'
import { num } from '@/lib/format'
import { LOG_SOURCES, logMatrix, totalsBySource } from '@/lib/logStore'
import { t } from '@/i18n'

// The same series and errors as in hub/overview.js, on demo data
const NO_ERROR = ref('')

export function useHostSeries(ask) {
  const tel = useTelemetry()
  const data = computed(() => {
    void tel.state.updatedAt
    const q = ask()
    if (!q) return { metric: '', past: false, times: [], byHost: {} }
    const names = q.hosts ?? tel.HOSTS.map((h) => h.id)
    return {
      metric: q.metric,
      past: false,
      times: Array.from({ length: tel.period.value.points }, (_, i) => tel.timeAt(i)),
      byHost: Object.fromEntries(names.filter((n) => tel.state.series[n]).map((n) => [n, tel.state.series[n][q.metric].slice()])),
    }
  })
  return { data, failed: NO_ERROR }
}

const HOUR = 3_600_000
const TOP = 4
export function useLogErrors() {
  const tel = useTelemetry()
  const data = computed(() => {
    void tel.state.anchor
    const M = logMatrix(tel)
    const now = totalsBySource(M, M.end - HOUR, M.end)
    const errors = now.reduce((a, s) => a + s[0], 0)
    const before = M.end - M.start >= 2 * HOUR ? totalsBySource(M, M.end - 2 * HOUR, M.end - HOUR).reduce((a, s) => a + s[0], 0) : 0
    const top = LOG_SOURCES.map((s) => ({ key: String(s.idx), label: `${s.host ?? s.via} · ${s.name}`, n: now[s.idx][0], query: s.host ? { host: s.host } : {} }))
      .filter((x) => x.n)
      .sort((a, b) => b.n - a.n)
      .slice(0, TOP)
    return { errors, delta: before ? ((errors - before) / before) * 100 : null, top }
  })
  return { visible: ref(true), data, failed: NO_ERROR }
}

export const useHubState = () => ref({ healthy: HUB.healthy, note: `${HUB.version} · TSDB ${t('format.gb', { n: num(HUB.tsdbGb, 1) })}` })
