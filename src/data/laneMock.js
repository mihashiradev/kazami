// Series, logs and events for the shared chart panel in the demo: the same on the service, container and host pages
import { computed } from 'vue'
import { containerSeries } from '@/lib/containers'
import { isProblem } from '@/lib/containerRows'
import { hostSections } from '@/lib/hostDetail'
import { LOG_SOURCES, histogram, logMatrix } from '@/lib/logStore'
import { mean } from '@/lib/format'
import { noiseAt } from '@/lib/random'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

const FINE = 3 // points per telemetry step: on a wide lane 24 points look like a broken line
const MIN = 60_000

/** Time of the lane points */
export function finePoints(tel) {
  const { points, step } = tel.period.value
  const start = tel.timeAt(0)
  const stepMs = (step * MIN) / FINE
  return { n: (points - 1) * FINE + 1, start, stepMs, end: start + (points - 1) * step * MIN }
}

/** Time of the points for the page: labels, the selected window and the link to logs for it */
export function pagePoints(tel) {
  const points = computed(() => finePoints(tel))
  const timeAt = (i) => points.value.start + i * points.value.stepMs
  return {
    tips: computed(() => Array.from({ length: points.value.n }, (_, i) => stamp(timeAt(i)))),
    timeAt,
    period: computed(() => tel.state.period),
    zoom: null,
    logs: true,
    live: computed(() => tel.state.autoRefresh),
  }
}

/** Points between telemetry steps: the steps themselves do not change, the jitter follows the range of the series */
export function fine(values, key) {
  const steps = values.slice(1).map((v, i) => (v == null || values[i] == null ? null : Math.abs(v - values[i])))
  const amp = (mean(steps) ?? 0) * 0.7
  const peak = Math.max(...values.filter((v) => v != null))
  const out = []
  values.forEach((v, i) => {
    out.push(v)
    if (i === values.length - 1) return
    for (let k = 1; k < FINE; k++) {
      const next = values[i + 1]
      // Hold the last value before a break: fineChart knows the exact place of the break
      out.push(v == null ? null : next == null ? v : Math.min(peak, Math.max(0, v + ((next - v) * k) / FINE + noiseAt(`${key}f`, i * FINE + k) * amp)))
    }
  })
  return out
}

/** The same hour a day earlier: a similar shape, its own values */
export const before = (values, key) => {
  const avg = mean(values) ?? 0
  return values.map((v, i) => (v == null ? avg * (0.94 + noiseAt(`${key}y`, i) * 0.1) : avg * 0.35 + v * 0.58 + avg * noiseAt(`${key}y`, i) * 0.12))
}

export const add = (lists) => lists[0].map((_, i) => (lists.every((l) => l[i] == null) ? null : lists.reduce((n, l) => n + (l[i] ?? 0), 0)))

const fineChart = (c, key, host, tel) => {
  const { n, stepMs, end } = finePoints(tel)
  const last = host.online ? n : n - Math.ceil((host.silentMin * MIN - (Date.now() - end)) / stepMs)
  return { ...c, series: c.series.map((s, k) => ({ ...s, values: fine(s.values, `${key}${c.id}${k}`).map((v, i) => (i < last ? v : null)) })) }
}
const running = (chart) => chart.series.some((s) => s.values.some((v) => v != null))

/** Container charts; empty if it did not run during the period */
export function containerCharts(c, host, tel) {
  const charts = containerSeries(c, host, tel.state.series[host.id], tel.period.value).map((x) => fineChart(x, c.id, host, tel))
  if (!running(charts[0])) return []
  const [cpu, mem] = charts.map((x) => x.series[0].values)
  // The last point is the same number as in the lists
  if (cpu.at(-1) != null && c.cpuNow != null) cpu[cpu.length - 1] = c.cpuNow
  if (mem.at(-1) != null && c.memNow != null) mem[mem.length - 1] = c.memNow
  charts[0].prev = before(cpu, `${c.id}cpu`)
  // The leak started today: yesterday memory was flat
  charts[1].prev = c.status === 'restarting' ? mem.map((_, i) => c.memLimitMb * (0.44 + noiseAt(`${c.id}y`, i) * 0.03)) : before(mem, `${c.id}mem`)
  return charts
}

/** Host sections with yesterday's lines on the main charts */
export function hostCharts(host, tel) {
  const prev = {
    'cpu-usage': (s) => add(s.map((x) => x.values)),
    'cpu-load': (s) => s[0].values,
    'mem-usage': (s) => s[0].values,
  }
  return hostSections(host, tel.state.series[host.id]).map((sec) => ({
    ...sec,
    charts: sec.charts.map((c) => {
      const chart = fineChart(c, host.id, host, tel)
      const base = prev[c.id]?.(chart.series)
      return base ? { ...chart, prev: before(base, `${host.id}${c.id}`) } : chart
    }),
  }))
}

/** Log lines by bar: [[errors, warnings, info, debug], …]; null — no logs */
export function logBars(tel, match) {
  const sources = LOG_SOURCES.filter(match)
  return sources.length ? histogram(logMatrix(tel), sources, [1, 1, 1, 1]) : null
}

// ——— Failures and events ———

const sick = (c) => (isProblem(c) ? (c.stateKey === 'unhealthy' ? 'warn' : 'crit') : c.stateKey === 'ok' ? 'ok' : 'off')
const quietMin = (c, host) => (c.stateKey === 'silent' ? host.silentMin : c.sinceMin) ?? 0
const ago = (min) => Date.now() - min * MIN

/** A failure that is still going on: { at, tone }; null — all is well */
export function incidentOf(containers) {
  const bad = containers.filter(isProblem)
  if (!bad.length) return null
  return { at: ago(Math.max(...bad.map((c) => c.sinceMin))), tone: bad.some((c) => sick(c) === 'crit') ? 'crit' : 'warn' }
}

/** When the container stopped working normally and what color that is */
export const troubleOf = (c, host) => (c.stateKey === 'ok' ? null : { at: ago(quietMin(c, host)), tone: sick(c) })

/** Container events: [{ id, at, tone, text, detail, to }]. where — what tells it apart from its neighbours */
export function containerEvents(c, host, where = '') {
  const out = []
  const push = (kind, min, tone, text, detail = '') => out.push({ id: `${c.id}${kind}`, at: ago(min), tone, text, detail: [where, detail].filter(Boolean).join(' · ') })
  if (c.status === 'restarting') {
    push('last', Math.max(1, Math.round(c.sinceMin / c.restarts / 2)), 'crit', t('services.event.restarted', c.restarts), c.reason)
    push('first', c.sinceMin, 'crit', t('services.event.crashed'), c.reason)
  } else if (c.status === 'exited') push('exit', c.sinceMin, 'crit', t('services.event.crashed'), c.reason)
  else if (c.stateKey === 'unhealthy') push('sick', c.sinceMin, 'warn', t('containers.page.issueUnhealthy'), c.reason)
  else if (c.stateKey === 'stopped') push('stop', c.sinceMin, 'off', t('services.event.stopped'))
  else if (c.stateKey === 'silent') push('silent', quietMin(c, host), 'off', t('services.event.silent'))
  // When the current version was deployed
  const age = Math.round(c.startedMin === c.sinceMin ? c.sinceMin + 60 * 24 * (2.4 + noiseAt(c.id, 1) * 2) : c.startedMin)
  push('start', age, 'ok', t('services.event.version', { v: c.tag }))
  return out
}
