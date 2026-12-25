// Service details for the demo: lanes on a shared time axis, events, frequent log lines.
// The hub will assemble this from agent metrics, container events and log search
import { containerSeries } from '@/lib/containers'
import { isProblem } from '@/lib/containerRows'
import { LEVELS, LEVEL_LABEL } from '@/lib/logFields'
import { LOG_SOURCES, SLICES, logMatrix, scanLogs } from '@/lib/logStore'
import { bytesMb, mean } from '@/lib/format'
import { noiseAt } from '@/lib/random'
import { t } from '@/i18n'

const FINE = 3 // points per telemetry step: on a wide lane 24 points look like a broken line
const TOP = 4 // lines per lane, the other containers as one sum

/** Time of the lane points */
export function finePoints(tel) {
  const { points, step } = tel.period.value
  const start = tel.timeAt(0)
  const stepMs = (step * 60000) / FINE
  return { n: (points - 1) * FINE + 1, start, stepMs, end: start + (points - 1) * step * 60000 }
}

/** Points between telemetry steps: the steps themselves do not change, the jitter follows the range of the series */
function fine(values, key) {
  const steps = values.slice(1).map((v, i) => (v == null || values[i] == null ? null : Math.abs(v - values[i])))
  const amp = (mean(steps) ?? 0) * 0.7
  const peak = Math.max(...values.filter((v) => v != null))
  const out = []
  values.forEach((v, i) => {
    out.push(v)
    if (i === values.length - 1) return
    for (let k = 1; k < FINE; k++) {
      const next = values[i + 1]
      out.push(v == null || next == null ? null : Math.min(peak, Math.max(0, v + ((next - v) * k) / FINE + noiseAt(`${key}f`, i * FINE + k) * amp)))
    }
  })
  return out
}

/** The same hour a day earlier: a similar shape, its own values */
const before = (values, key) => {
  const avg = mean(values) ?? 0
  return values.map((v, i) => (v == null ? avg * (0.94 + noiseAt(`${key}y`, i) * 0.1) : avg * 0.35 + v * 0.58 + avg * noiseAt(`${key}y`, i) * 0.12))
}
const add = (lists) => lists[0].map((_, i) => (lists.every((l) => l[i] == null) ? null : lists.reduce((n, l) => n + (l[i] ?? 0), 0)))
const level = (r, warn, crit) => (r >= crit ? 'crit' : r >= warn ? 'warn' : 'ok')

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

/** Resources. One container — a line and a limit, several — each one's share stacked on the others */
function resourceLanes(s, tel) {
  const lane = (id, title, unit, decimals, extra) => ({ id: `${s.id}-${id}`, title, unit, decimals, level: 'ok', sub: '', ...extra })
  const cpu = (extra) => lane('cpu', 'CPU', '%', 1, extra)
  const mem = (extra) => lane('mem', t('hosts.chart.memory'), t('hosts.unit.mb'), 0, { bytes: true, ...extra })

  if (!s.containers.length) {
    const own = (base, d, key) => fine(s.wave.map((w) => (w == null ? null : base * (1 + (w - 1) * d))), `${s.id}${key}`)
    const [a, b] = [own(s.cpu, 1, 'cpu'), own(s.mem, 0.1, 'mem')]
    return [cpu({ series: [{ name: s.name, values: a }], prev: before(a, `${s.id}cpu`) }), mem({ series: [{ name: s.name, values: b }], prev: before(b, `${s.id}mem`) })]
  }

  const per = s.containers
    .map((c) => {
      const charts = containerSeries(c, c.hostObj, tel.state.series[c.host], tel.period.value)
      const get = (i, k = 0) => fine(charts[i].series[k].values, `${c.id}${i}${k}`)
      const [a, b] = [get(0), get(1)]
      // The last point is the same number as in the lists
      if (a.at(-1) != null && c.cpuNow != null) a[a.length - 1] = c.cpuNow
      if (b.at(-1) != null && c.memNow != null) b[b.length - 1] = c.memNow
      return { c, name: s.hosts.length > 1 ? c.host : c.name, cpu: a, mem: b, rx: get(2), tx: get(2, 1), read: get(3), write: get(3, 1) }
    })
    .filter((p) => p.cpu.some((v) => v != null))
  if (!per.length) return []

  const both = (id, title, unit, decimals, a, b, names) =>
    lane(id, title, unit, decimals, { kind: 'mirror', series: [{ name: names[0], values: add(per.map((p) => p[a])) }, { name: names[1], values: add(per.map((p) => p[b])) }] })
  const rest = [
    both('net', t('hosts.chart.network'), t('hosts.unit.kbps'), 0, 'rx', 'tx', [t('containers.chart.rx'), t('containers.chart.tx')]),
    both('io', t('hosts.chart.disk'), t('hosts.unit.mbps'), 1, 'read', 'write', [t('hosts.chart.read'), t('hosts.chart.write')]),
  ]

  if (per.length === 1) {
    const [{ c, cpu: a, mem: b }] = per
    const usual = c.status === 'restarting' ? b.map((_, i) => c.memLimitMb * (0.44 + noiseAt(`${c.id}y`, i) * 0.03)) : before(b, `${c.id}mem`)
    const ratio = c.memRatio
    return [
      cpu({ series: [{ name: per[0].name, values: a }], prev: before(a, `${c.id}cpu`) }),
      mem({
        series: [{ name: per[0].name, values: b }],
        prev: usual,
        level: ratio == null ? 'ok' : level(ratio, 0.8, 0.9),
        sub: t('services.m.ofMax', { n: bytesMb(c.memLimitMb) }),
        threshold: { value: c.memLimitMb, label: t('services.m.limit', { v: bytesMb(c.memLimitMb) }) },
      }),
      ...rest,
    ]
  }

  const stack = (key) => {
    const list = per.slice(0, TOP).map((p) => ({ name: p.name, values: p[key] }))
    const others = per.slice(TOP)
    if (others.length) list.push({ name: t('services.page.others', others.length), values: add(others.map((p) => p[key])) })
    return { series: list, stacked: true, prev: before(add(list.map((x) => x.values)), `${s.id}${key}`) }
  }
  return [cpu(stack('cpu')), mem(stack('mem')), ...rest]
}

const logSources = (s) => LOG_SOURCES.filter((x) => (s.origin === 'otlp' ? x.id === `svc:${s.name}` : s.containers.some((c) => x.id === `ctr:${c.id}`)))

/** How many lines came in: errors at the bottom, so they show even in a large stream */
function logLane(s, tel) {
  const sources = logSources(s)
  if (!sources.length) return null
  const M = logMatrix(tel)
  const p = finePoints(tel)
  const upTo = [[0], [0], [0]] // running sums by segment: errors, warnings, other
  for (let k = 0; k < SLICES; k++) {
    const sum = [0, 0, 0, 0]
    for (const src of sources) for (let l = 0; l < 4; l++) sum[l] += M.counts[(src.idx * SLICES + k) * 4 + l]
    ;[sum[0], sum[1], sum[2] + sum[3]].forEach((v, l) => upTo[l].push(upTo[l][k] + v))
  }
  const at = (list, ms) => list[Math.min(SLICES, Math.max(0, Math.round((ms - M.start) / M.sliceMs)))]
  const row = (l) => Array.from({ length: p.n }, (_, i) => at(upTo[l], p.start + i * p.stepMs) - at(upTo[l], p.start + (i - 1) * p.stepMs))
  const total = (l) => upTo[l][SLICES]
  return {
    id: `${s.id}-logs`,
    title: t('services.page.tabLogs'),
    unit: '',
    decimals: 0,
    kind: 'bars',
    stacked: true,
    level: 'ok',
    // The number is errors for the whole period: nobody expects a line count in the last bar
    total: { value: total(0), level: total(0) ? 'crit' : 'ok', label: t('services.page.errorsN', total(0)) },
    sub: t('services.page.warningsN', total(1)),
    series: [
      { name: LEVEL_LABEL.error, values: row(0) },
      { name: LEVEL_LABEL.warn, values: row(1) },
      { name: t('services.page.otherLines'), values: row(2) },
    ],
    colors: ['var(--status-crit)', 'var(--status-warn)', 'var(--neutral)'],
  }
}

export function lanesOf(s, tel, typedTitle) {
  const resources = resourceLanes(s, tel)
  const logs = logLane(s, tel)
  const many = s.total > 1
  const legend = resources[0]?.stacked ? resources[0].series.map((x) => x.name) : []
  return [
    { key: 'typed', title: typedTitle, note: '', legend: [], lanes: typedLanes(s) },
    { key: 'resources', title: t('services.page.resources'), note: many ? t(s.origin === 'otlp' ? 'services.page.sumInstances' : 'services.page.sumContainers') : '', legend, lanes: resources },
    { key: 'logs', title: '', note: '', legend: [], lanes: logs ? [logs] : [] },
  ].filter((g) => g.lanes.length)
}

// ——— State over time ———

const sick = (c) => (isProblem(c) ? (c.stateKey === 'unhealthy' ? 'warn' : 'crit') : c.stateKey === 'ok' ? 'ok' : 'off')
const quietMin = (c) => (c.stateKey === 'silent' ? c.hostObj.silentMin : c.sinceMin) ?? 0

/** State bars: [{ id, name, to, parts: [{ from, to, tone }] }] in fractions of the period */
export function statesOf(s, tel) {
  const p = finePoints(tel)
  const at = (min) => Math.min(1, Math.max(0, 1 - (min * 60000) / (p.end - p.start)))
  return s.containers.map((c) => {
    const cut = c.stateKey === 'ok' ? 1 : at(quietMin(c))
    return {
      id: c.id,
      name: s.hosts.length > 1 ? c.host : c.name,
      to: `/hosts/${c.host}/containers/${c.name}`,
      label: c.state.label,
      parts: [{ from: 0, to: cut, tone: 'ok' }, { from: cut, to: 1, tone: sick(c) }].filter((x) => x.to > x.from),
    }
  })
}

/** A failure that is still going on: since when and how serious; null — all is well */
export function incidentOf(s) {
  const bad = s.containers.filter(isProblem)
  if (!bad.length) return null
  const first = bad.reduce((a, c) => (c.sinceMin > a.sinceMin ? c : a))
  return { at: Date.now() - first.sinceMin * 60000, tone: bad.some((c) => sick(c) === 'crit') ? 'crit' : 'warn' }
}

// ——— Events ———

/** Newest first: [{ id, min, tone, text, detail, to }] */
export function eventsOf(s) {
  const many = s.containers.length > 1
  const out = s.alerts.map((a) => ({ id: `a${a.id}`, min: a.sinceMin, tone: a.severity === 'critical' ? 'crit' : 'warn', text: t('services.event.alert', { name: a.name }), detail: '', to: '/alerts' }))
  for (const c of s.containers) {
    const where = many ? (s.hosts.length > 1 ? c.host : c.name) : ''
    const push = (kind, min, tone, text, detail = '') => out.push({ id: `${c.id}${kind}`, min, tone, text, detail: [where, detail].filter(Boolean).join(' · '), to: `/hosts/${c.host}/containers/${c.name}` })
    if (c.status === 'restarting') {
      push('last', Math.max(1, Math.round(c.sinceMin / c.restarts / 2)), 'crit', t('services.event.restarted', c.restarts), c.reason)
      push('first', c.sinceMin, 'crit', t('services.event.crashed'), c.reason)
    } else if (c.status === 'exited') push('exit', c.sinceMin, 'crit', t('services.event.crashed'), c.reason)
    else if (c.stateKey === 'unhealthy') push('sick', c.sinceMin, 'warn', t('containers.page.issueUnhealthy'), c.reason)
    else if (c.stateKey === 'stopped') push('stop', c.sinceMin, 'off', t('services.event.stopped'))
    else if (c.stateKey === 'silent') push('silent', quietMin(c), 'off', t('services.event.silent'))
    // When the current version was deployed
    const age = Math.round(c.startedMin === c.sinceMin ? c.sinceMin + 60 * 24 * (2.4 + noiseAt(c.id, 1) * 2) : c.startedMin)
    push('start', age, 'ok', t('services.event.version', { v: c.tag }))
  }
  return out.sort((a, b) => a.min - b.min)
}

// ——— Frequent lines ———

/** Numbers, addresses and time differ in similar lines: lines are grouped by the rest */
const shape = (msg) => msg.replace(/\b[0-9a-f]{6,}\b/gi, '#').replace(/\d+([.,]\d+)*/g, '#')

/** Errors and warnings of the period, grouped by meaning: errors first, then by number of repeats */
export function frequentLines(s, tel, limit = 6) {
  const sources = logSources(s)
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
