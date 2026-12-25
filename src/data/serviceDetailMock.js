// Service details for the demo: lanes on a shared time axis, events, frequent log lines.
// The hub will assemble this from agent metrics, container events and log search
import { LEVELS } from '@/lib/logFields'
import { LOG_SOURCES, logMatrix, scanLogs } from '@/lib/logStore'
import { containerLanes, logsLane, stateParts } from '@/lib/lanes'
import { add, before, containerCharts, containerEvents, fine, logBars, troubleOf } from './laneMock'
import { t } from '@/i18n'

const TOP = 4 // lines per lane, the other containers as one sum

// ——— Lanes ———

/** Ready-made charts of the type */
function typedLanes(s) {
  return s.charts.map((c) => {
    const main = s.main.find((m) => m.key === c.of)
    const series = c.series.map((x) => ({ name: x.name, values: fine(x.values, `${c.id}${x.name}`) }))
    return {
      ...c,
      series,
      prev: c.compare ? before(c.stacked ? add(series.map((x) => x.values)) : series[0].values, c.id) : null,
      level: main?.level ?? 'ok',
      sub: main?.ratio != null && c.threshold ? main.sub : '',
    }
  })
}

/** How the containers of a service differ from each other: by host or by name */
const nameIn = (s) => (c) => (s.hosts.length > 1 ? c.host : c.name)

/** Resources. One container — a line and a limit, several — each one's share stacked on the others */
function resourceLanes(s, tel) {
  const cpu = { id: 'cpu', title: 'CPU', unit: '%', decimals: 1 }
  const mem = { id: 'mem', title: t('hosts.chart.memory'), unit: t('hosts.unit.mb'), decimals: 0, bytes: true }

  if (!s.containers.length) {
    const own = (lane, base, d) => {
      const values = fine(s.wave.map((w) => (w == null ? null : base * (1 + (w - 1) * d))), `${s.id}${lane.id}`)
      return { ...lane, series: [{ name: s.name, values }], prev: before(values, `${s.id}${lane.id}`) }
    }
    return [own(cpu, s.cpu, 1), own(mem, s.mem, 0.1)]
  }

  const per = s.containers.map((c) => ({ c, name: nameIn(s)(c), charts: containerCharts(c, c.hostObj, tel) })).filter((p) => p.charts.length)
  if (!per.length) return []
  if (per.length === 1) return containerLanes(per[0].charts, per[0].c, per[0].c.hostObj.cores)

  const stack = (lane, i) => {
    const values = (p) => p.charts[i].series[0].values
    const series = per.slice(0, TOP).map((p) => ({ name: p.name, values: values(p) }))
    const others = per.slice(TOP)
    if (others.length) series.push({ name: t('services.page.others', others.length), values: add(others.map(values)) })
    return { ...lane, series, stacked: true, prev: before(add(series.map((x) => x.values)), `${s.id}${lane.id}`) }
  }
  const both = (i) => {
    const chart = per[0].charts[i]
    return { ...chart, kind: 'mirror', series: chart.series.map((x, k) => ({ name: x.name, values: add(per.map((p) => p.charts[i].series[k].values)) })) }
  }
  return [stack(cpu, 0), stack(mem, 1), both(2), both(3)]
}

const logsOf = (s) => (x) => (s.origin === 'otlp' ? x.id === `svc:${s.name}` : s.containers.some((c) => x.id === `ctr:${c.id}`))

export function lanesOf(s, tel, typedTitle) {
  const resources = resourceLanes(s, tel)
  const logs = logBars(tel, logsOf(s))
  return [
    { key: 'typed', title: typedTitle, lanes: typedLanes(s) },
    {
      key: 'resources',
      title: t('services.page.resources'),
      note: s.total > 1 ? t(s.origin === 'otlp' ? 'services.page.sumInstances' : 'services.page.sumContainers') : '',
      legend: resources[0]?.stacked ? resources[0].series.map((x) => x.name) : [],
      lanes: resources,
    },
    { key: 'logs', lanes: logs ? [logsLane(logs)] : [] },
  ].filter((g) => g.lanes.length)
}

// ——— State and events ———

/** Container state bars */
export function statesOf(s, points) {
  const alive = points.tips.value.map(() => 1)
  return s.containers.map((c) => ({
    id: c.id,
    name: nameIn(s)(c),
    to: `/hosts/${c.host}/containers/${c.name}`,
    label: c.state.label,
    parts: stateParts(alive, points, troubleOf(c, c.hostObj)),
  }))
}

/** Newest first */
export function eventsOf(s) {
  const many = s.containers.length > 1
  return [
    ...s.alerts.map((a) => ({ id: `a${a.id}`, at: Date.now() - a.sinceMin * 60_000, tone: a.severity === 'critical' ? 'crit' : 'warn', text: t('services.event.alert', { name: a.name }), to: '/alerts' })),
    ...s.containers.flatMap((c) => containerEvents(c, c.hostObj, many ? nameIn(s)(c) : '').map((e) => ({ ...e, to: `/hosts/${c.host}/containers/${c.name}` }))),
  ].sort((a, b) => b.at - a.at)
}

// ——— Frequent lines ———

/** Numbers, addresses and time differ in similar lines: lines are grouped by the rest */
const shape = (msg) => msg.replace(/\b[0-9a-f]{6,}\b/gi, '#').replace(/\d+([.,]\d+)*/g, '#')

/** Errors and warnings of the period, grouped by meaning: errors first, then by number of repeats */
export function frequentLines(s, tel, limit = 6) {
  const sources = LOG_SOURCES.filter(logsOf(s))
  if (!sources.length) return []
  const M = logMatrix(tel)
  const { lines } = scanLogs(M, { sources, levelMask: [1, 1, 0, 0], from: M.start, to: M.end, limit: 4000 })
  const map = new Map()
  for (const l of lines) {
    const key = l.level + shape(l.msg)
    const seen = map.get(key)
    if (seen) seen.n++
    else map.set(key, { key, level: l.level, msg: l.msg, n: 1, last: l.ts })
  }
  return [...map.values()].sort((a, b) => LEVELS.indexOf(a.level) - LEVELS.indexOf(b.level) || b.n - a.n).slice(0, limit)
}
