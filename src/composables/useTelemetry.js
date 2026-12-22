import { reactive, computed } from 'vue'
import { HOSTS, METRICS, PERIODS } from '@/data/mock'
import { lastValue } from '@/lib/format'
import { hostById } from '@/data/fleetMock'
import { hash, seeded } from '@/lib/random'
import { localeTag } from '@/i18n'

// The shared telemetry store. For now series are generated locally;
// once a hub is connected, generate()/tick() are replaced with API requests.

const REFRESH_MS = 5000
const FLEET_PHASE = 0.9
// Short days of the week in the interface language, capitalized: Mon, Tue…
const weekday = new Intl.DateTimeFormat(localeTag(), { weekday: 'short' })
const dayName = (d) => {
  const s = weekday.format(d).replace(/\.$/, '')
  return s.charAt(0).toUpperCase() + s.slice(1)
}

const clamp = (v, metric) => Math.min(metric.max ?? Infinity, Math.max(0, v))

const state = reactive({
  period: '6h',
  metric: 'cpu',
  focusHost: null,
  autoRefresh: true,
  anchor: new Date(),
  updatedAt: new Date(),
  series: {},
})

const period = computed(() => PERIODS.find((p) => p.key === state.period))

/** Host series for a period: { host: { metric: values } } */
export function hostSeries(p) {
  const series = {}
  for (const host of HOSTS) {
    series[host.id] = {}
    for (const m of METRICS) {
      const rnd = seeded(hash(host.id + m.key + p.key))
      const base = host.base[m.key]
      const amp = base * m.noise
      // A load wave common to the fleet plus a small shift per host
      const phase = FLEET_PHASE + (rnd() - 0.5) * 1.2
      const values = []
      for (let i = 0; i < p.points; i++) {
        const wave = Math.sin((i / p.points) * Math.PI * 2 * p.cycles + phase)
        let v = base + amp * wave + (rnd() - 0.5) * amp * 0.6
        if (m.key === 'disk') v = base - (p.points - 1 - i) * 0.02 * (p.step / 15) + (rnd() - 0.5) * 0.2
        values.push(+clamp(v, m).toFixed(3))
      }
      if (!host.online) values.fill(null, p.points - 3)
      series[host.id][m.key] = values
    }
  }
  return series
}

function generate() {
  state.series = hostSeries(period.value)
  state.anchor = new Date()
  state.updatedAt = new Date()
}

function tick() {
  for (const host of HOSTS) {
    if (!host.online) continue
    for (const m of METRICS) {
      const values = state.series[host.id][m.key]
      const last = values[values.length - 1]
      const base = host.base[m.key]
      const drift = m.key === 'disk' ? 0.02 : base * m.noise * 0.35
      const next = last + (Math.random() - 0.5) * drift * 2 + (base - last) * 0.12
      values[values.length - 1] = +clamp(next, m).toFixed(3)
    }
  }
  state.updatedAt = new Date()
}

const labels = computed(() => {
  const p = period.value
  const end = state.anchor.getTime()
  return Array.from({ length: p.points }, (_, i) => {
    const d = new Date(end - (p.points - 1 - i) * p.step * 60000)
    const time = d.toLocaleTimeString(localeTag(), { hour: '2-digit', minute: '2-digit' })
    return p.key === '7d' ? `${dayName(d)} ${time}` : time
  })
})

/** Short X axis labels (for 7d only the day of the week) */
const axisLabels = computed(() =>
  period.value.key === '7d' ? labels.value.map((l) => l.split(' ')[0]) : labels.value,
)

const onlineHosts = computed(() => HOSTS.filter((h) => h.online))

function hostValue(hostId, metricKey) {
  const values = state.series[hostId]?.[metricKey]
  return values ? lastValue(values) : null
}

/** Time of the series point with index i (ms) */
function timeAt(i) {
  const p = period.value
  return state.anchor.getTime() - (p.points - 1 - i) * p.step * 60000
}

function setPeriod(key) {
  if (state.period === key) return
  state.period = key
  generate()
}

let timer = null
function ensureTimer() {
  if (timer) return
  timer = setInterval(() => {
    if (state.autoRefresh && !document.hidden) tick()
  }, REFRESH_MS)
}

generate()

// By default the host busiest by CPU is in focus
state.focusHost = [...onlineHosts.value].sort((a, b) => hostValue(b.id, 'cpu') - hostValue(a.id, 'cpu'))[0]?.id ?? null

export function useTelemetry() {
  ensureTimer()
  return {
    state,
    period,
    labels,
    axisLabels,
    onlineHosts,
    hostValue,
    timeAt,
    hostById,
    setPeriod,
    refresh: tick,
    HOSTS,
    METRICS,
    PERIODS,
    REFRESH_MS,
  }
}
