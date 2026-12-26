// Service details for the demo: lanes on a shared time axis, events, frequent log lines.
// The hub will assemble this from agent metrics, container events and log search
import { foldLines } from '@/lib/logLines'
import { LOG_SOURCES, logMatrix, scanLogs } from '@/lib/logStore'
import { add, containerLanes, logsLane, stackOf, stateParts } from '@/lib/lanes'
import { typeLabel } from '@/lib/services'
import { before, containerCharts, containerEvents, fine, logBars, troubleOf } from './laneMock'
import { t } from '@/i18n'

// ——— Lanes ———

/** Ready-made charts of the type */
function typedLanes(s, charts) {
  return charts.map((c) => {
    const main = s.main.find((m) => m.key === c.of)
    const series = c.series.map((x) => ({ name: x.name, values: fine(x.values, `${c.id}${x.name}`) }))
    return {
      ...c,
      series,
      prev: c.compare ? before(c.stacked ? add(series.map((x) => x.values)) : series[0].values, c.id) : null,
      level: main?.level ?? 'ok',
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
    const series = stackOf(per.map((p) => ({ name: p.name, values: p.charts[i].series[0].values })))
    return { ...lane, series, stacked: true, prev: before(add(series.map((x) => x.values)), `${s.id}${lane.id}`) }
  }
  const both = (i) => {
    const chart = per[0].charts[i]
    return { ...chart, kind: 'mirror', series: chart.series.map((x, k) => ({ name: x.name, values: add(per.map((p) => p.charts[i].series[k].values)) })) }
  }
  return [stack(cpu, 0), stack(mem, 1), both(2), ...(per[0].charts[3] ? [both(3)] : [])]
}

const logsOf = (s) => (x) => (s.origin === 'otlp' ? x.id === `svc:${s.name}` : s.containers.some((c) => x.id === `ctr:${c.id}`) || x.id === `svc:${s.told?.name}`)

export function lanesOf(s, tel) {
  if (s.cluster && !s.containers.length) return []
  const resources = resourceLanes(s, tel)
  const logs = logBars(tel, logsOf(s))
  return [
    { key: 'requests', title: t('services.page.requests'), lanes: typedLanes(s, s.asked) },
    { key: 'typed', title: s.type ? t('services.page.typed', { type: typeLabel(s) }) : '', lanes: typedLanes(s, s.own) },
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

/** Errors and warnings of the period, grouped by meaning; null — the service has no logs */
export function frequentLines(s, tel) {
  const sources = LOG_SOURCES.filter(logsOf(s))
  if (!sources.length) return null
  const M = logMatrix(tel)
  const { lines } = scanLogs(M, { sources, levelMask: [1, 1, 0, 0], from: M.start, to: M.end, limit: 4000 })
  return foldLines(lines)
}
