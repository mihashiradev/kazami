// Lanes of the shared chart panel: what to show as a number, what to compare with and which view to pick.
// The series are prepared by the data source (@backend/hostPage, @backend/services), the same for demo and hub.
import { LEVEL_LABEL } from '@/lib/logFields'
import { level } from '@/lib/hostRows'
import { bytesMb, num } from '@/lib/format'
import { t } from '@/i18n'

const DAY = 86_400_000
/** What to compare with: up to a day with yesterday, longer with last week */
export const lookBack = (span) => (span <= DAY * 1.05 ? DAY : DAY * 7)

/** The sum of the series point by point; empty where all are silent */
export const add = (lists) => lists[0].map((_, i) => (lists.every((l) => l[i] == null) ? null : lists.reduce((n, l) => n + (l[i] ?? 0), 0)))

const sum = (list) => list.reduce((n, v) => (v == null ? n : (n ?? 0) + v), null)

/** The series point under the cursor. Bars have their own grid: there are fewer of them than points */
export const indexOf = (lane, i, count) => {
  const n = lane.series[0]?.values.length ?? 0
  return n === count || count < 2 ? i : Math.min(n - 1, Math.floor((i / (count - 1)) * n))
}

/** The main number of a lane: { value, name }. head: sum is all together, max is the highest series, otherwise the first */
export function headAt(lane, i) {
  const values = lane.series.map((s) => s.values[i])
  if (lane.head === 'max') {
    const k = values.reduce((best, v, j) => (v != null && (values[best] == null || v > values[best]) ? j : best), 0)
    return { value: values[k], name: lane.series[k].name }
  }
  return { value: (lane.head ?? (lane.stacked ? 'sum' : 'first')) === 'sum' ? sum(values) : values[0], name: lane.series[0].name }
}

export const byRatio = (max, warn, crit) => (v) => (v == null || !max ? 'ok' : v / max >= crit ? 'crit' : v / max >= warn ? 'warn' : 'ok')

// ——— Container ———

/** CPU, memory with its limit, network and disk of one container */
export function containerLanes(charts, c, cores) {
  const limit = c.memLimitMb
  const how = {
    'ctr-cpu': { sub: cores ? t('containers.page.cpuSub', { n: cores }) : '', levelOf: byRatio(100, 0.6, 0.85) },
    'ctr-mem': { bytes: true, max: null, sub: limit ? t('charts.timeline.ofMax', { n: bytesMb(limit) }) : '', levelOf: byRatio(limit, 0.8, 0.9) },
    'ctr-net': { kind: 'mirror' },
    'ctr-io': { kind: 'mirror' },
  }
  return charts.map((x) => ({ ...x, ...how[x.id] }))
}

const TOP = 4 // lines per lane, the other containers as one sum
/** Each container's contribution stacked: rows are [{ name, values }] */
export function stackOf(rows) {
  const others = rows.slice(TOP)
  return others.length > 1 ? [...rows.slice(0, TOP), { name: t('services.page.others', others.length), values: add(others.map((r) => r.values)) }] : rows
}

// ——— Host ———

/** Host charts by section */
export function hostGroups(sections, host) {
  const lvl = (key) => (v) => level(key, v, host).slice(3) || 'ok'
  const how = {
    'cpu-usage': { max: null, levelOf: lvl('cpu'), sub: `${host.cores} vCPU` },
    'cpu-load': { levelOf: lvl('load'), sub: t('hosts.host.loadSub', host.cores) },
    // The system gives the cache back on demand, so the number is only what programs use
    'mem-usage': { head: 'first', levelOf: (v) => lvl('mem')(v == null ? null : (v / host.ramGb) * 100), subOf: (v) => (v == null ? '' : t('hosts.host.ramShare', { p: num((v / host.ramGb) * 100), n: host.ramGb })) },
    'disk-space': { max: null, head: 'max', levelOf: lvl('disk') },
    'disk-io': { kind: 'mirror' },
    'net-traffic': { kind: 'mirror' },
    temp: { max: null, levelOf: byRatio(100, 0.7, 0.8) },
    'disk-temp': { head: 'max' },
    'gpu-usage': { head: 'max' },
    'gpu-temp': { head: 'max' },
    fans: { head: 'max' },
  }
  return sections.map((s) => ({ key: s.id, title: s.title, lanes: s.charts.map((c) => ({ ...c, ...how[c.id] })) }))
}

// ——— Logs ———

/** How many lines arrived. counts: [[errors, warnings, info, debug], …] per bar */
export function logsLane(counts) {
  const row = (get) => counts.map(get)
  const total = (l) => counts.reduce((n, c) => n + c[l], 0)
  return {
    id: 'logs',
    title: t('charts.timeline.logs'),
    unit: t('charts.timeline.lines'),
    decimals: 0,
    kind: 'bars',
    stacked: true,
    // The number is errors over the whole period: nobody expects the line count of the last bar
    total: { value: total(0), level: total(0) ? 'crit' : 'ok', label: t('charts.timeline.errors', total(0)) },
    sub: t('charts.timeline.warnings', total(1)),
    series: [
      { name: LEVEL_LABEL.error, values: row((c) => c[0]) },
      { name: LEVEL_LABEL.warn, values: row((c) => c[1]) },
      { name: t('charts.timeline.otherLines'), values: row((c) => c[2] + c[3]) },
    ],
    colors: ['var(--status-crit)', 'var(--status-warn)', 'var(--neutral)'],
  }
}

// ——— State ———

/**
 * A state strip from the series itself: where there is data, it was up; where there is none, it was not.
 * After a failure starts, the failure color. A couple of empty points at the end: the agent has not sent fresh ones yet.
 */
export function stateParts(values, points, incident) {
  const n = values.length
  if (!n) return []
  const seen = values.findLastIndex((v) => v != null)
  const tones = values.map((v, i) => {
    if (incident && points.timeAt(i) >= incident.at) return incident.tone
    return v == null && !(i > seen && n - 1 - seen <= 2) ? 'off' : 'ok'
  })
  const parts = []
  tones.forEach((tone, i) => {
    const last = parts.at(-1)
    if (last?.tone === tone) last.to = (i + 1) / n
    else parts.push({ from: i / n, to: (i + 1) / n, tone })
  })
  return parts
}

/** Whether there was data at each point: 1 if any series of any chart has it, otherwise null */
export function presence(charts) {
  const rows = charts.flatMap((c) => c.series.map((s) => s.values))
  return Array.from({ length: Math.max(0, ...rows.map((r) => r.length)) }, (_, i) => (rows.some((r) => r[i] != null) ? 1 : null))
}
