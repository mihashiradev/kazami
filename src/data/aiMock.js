// Demo answers of Kazami AI. The answers are prepared in advance, but numbers and charts are taken
// from the same mocks as the rest of the interface (telemetry, containers, logs),
// so they match what is seen on the host pages and in the logs.
// On the hub a model answers instead of this file (api/hub/ai.js): steps are calls of its tools
// (metrics, logs, audit log), blocks are the structured answer.
import { byAmount } from '@/data/amountMock'
import { ALERTS, HOSTS, SOURCES } from '@/data/mock'
import { containerBy, containerSeries } from '@/lib/containers'
import { hostById } from '@/data/fleetMock'
import { LOG_SOURCES, SLICES, logMatrix } from '@/lib/logStore'
import { bytesMb, num } from '@/lib/format'
import { HAS_TRACES, tracesBetween } from '@/data/tracesMock'
import { allContainers } from '@/data/containerRowsMock'
import { isProblem } from '@/lib/containerRows'
import { localeTag, t } from '@/i18n'

const FIRING = ALERTS.filter((a) => a.state === 'firing')
const PENDING = ALERTS.filter((a) => a.state === 'pending')

// Answer blocks:
//   charts  — { items: [{ title, subtitle, unit, decimals, series, labels, threshold, to }] }
//   metrics — { title, rows: [{ label, to, value, delta, tone: 'bad' | 'good' | 'neutral' }] }
//   heading — { text }
//   bullets — { items: [a line with **bold** and `code`] }
//   verdict — { title, rows: [{ area, status: 'ok' | 'warn' | 'crit', rating, reason }] }
//   text    — { text }
//   next    — { items: [{ label, prompt } | { label, to }] }

// Questions about a specific host and container are asked only while they are in the set
export const SUGGESTIONS = byAmount([t('ai.suggest.attention'), t('ai.suggest.restarts'), t('ai.suggest.disk')], Object.fromEntries(['min', 'empty'].map((a) => [a, [t('ai.suggest.attention'), t('ai.suggest.containers'), t('ai.suggest.disks')]])))

const pct = (v, d = 1) => `${num(v, d)} %`
const signed = (v, d = 0, unit = '') => `${v > 0 ? '+' : v < 0 ? '−' : ''}${num(Math.abs(v), d)}${unit}`
// "pp" after the number
const PP = () => ` ${t('ai.mock.pp')}`

// Errors in logs by chart points (the sum of matrix segments per point)
function errorsByPoint(M, points, filter) {
  const per = SLICES / points
  const out = Array(points).fill(0)
  for (const src of LOG_SOURCES) {
    if (!filter(src)) continue
    for (let s = 0; s < SLICES; s++) out[Math.min(points - 1, Math.floor(s / per))] += M.counts[(src.idx * SLICES + s) * 4]
  }
  return out
}

function errorsInLast(M, minutes, filter, offset = 0) {
  const sliceMin = M.sliceMs / 60000
  const a = Math.max(0, SLICES - Math.round((minutes + offset) / sliceMin))
  const b = SLICES - Math.round(offset / sliceMin)
  let n = 0
  for (const src of LOG_SOURCES) {
    if (!filter(src)) continue
    for (let s = a; s < b; s++) n += M.counts[(src.idx * SLICES + s) * 4]
  }
  return n
}

const logsLink = (query) => ({ path: '/logs', query })

// ——— Scenario: queue-consumer restart loop ———
function oomScenario(tel) {
  const host = hostById('worker-01')
  const c = containerBy('worker-01', 'queue-consumer')
  const charts = containerSeries(c, host, tel.state.series['worker-01'], tel.period.value)
  const mem = charts.find((x) => x.id === 'ctr-mem')
  const L = logMatrix(tel)
  const points = tel.period.value.points
  const isConsumer = (s) => s.id === 'ctr:worker-01/queue-consumer'
  const isKernel = (s) => s.id === 'sys:worker-01'
  const memValues = mem.series[0].values
  const peak = Math.max(...memValues.filter((v) => v != null))
  const errNow = errorsInLast(L, 30, isConsumer)
  const errBefore = errorsInLast(L, 30, isConsumer, 30)
  const cpu = tel.hostValue('worker-01', 'cpu')
  const firstOom = Date.now() - c.sinceMin * 60000

  return {
    title: t('ai.mock.oom.title'),
    reasoning: t('ai.mock.oom.reasoning'),
    steps: [
      { kind: 'metrics', text: t('ai.mock.oom.stepMetrics'), to: `/hosts/worker-01/containers/queue-consumer` },
      { kind: 'logs', text: t('ai.mock.oom.stepErrors', { n: num(errNow) }), to: logsLink({ host: 'worker-01', name: 'queue-consumer', level: 'error' }) },
      { kind: 'logs', text: t('ai.mock.oom.stepKernel'), to: logsLink({ host: 'worker-01', name: 'journald', q: 'oom' }) },
      { kind: 'search', text: t('ai.mock.oom.stepDeploys') },
    ],
    blocks: [
      {
        type: 'charts',
        items: [
          {
            title: t('ai.mock.oom.memChart'),
            subtitle: `queue-consumer · ${t('ai.mock.mb')}`,
            unit: t('ai.mock.mb'),
            decimals: 0,
            series: [{ name: 'RSS', values: memValues }],
            threshold: { value: c.memLimitMb, label: t('ai.mock.oom.limit', { v: bytesMb(c.memLimitMb) }) },
            query: 'container_memory_rss_bytes{host="worker-01", container="queue-consumer"}',
            to: `/hosts/worker-01/containers/queue-consumer`,
          },
          {
            title: t('ai.mock.oom.errChart'),
            subtitle: `worker-01 · ${t('ai.mock.linesPerPoint')}`,
            unit: '',
            decimals: 0,
            series: [
              { name: t('ai.mock.oom.consumerErrors'), values: errorsByPoint(L, points, isConsumer) },
              { name: 'oom-killer', values: errorsByPoint(L, points, isKernel) },
            ],
            query: 'sum by (source) (rate(log_lines_total{host="worker-01", level="error"}[5m]))',
            to: logsLink({ host: 'worker-01', level: 'error' }),
          },
        ],
      },
      {
        type: 'metrics',
        title: t('ai.mock.keyMetrics'),
        rows: [
          { label: t('ai.mock.oom.memPeak'), to: `/hosts/worker-01/containers/queue-consumer`, value: bytesMb(peak), delta: t('ai.mock.oom.ofLimit', { n: num((peak / c.memLimitMb) * 100) }), tone: 'bad' },
          { label: t('ai.mock.oom.restarts'), to: `/hosts/worker-01/containers/queue-consumer`, value: String(c.restarts), delta: t('ai.mock.oom.inMin', { n: c.sinceMin }), tone: 'bad' },
          { label: t('ai.mock.oom.errors30'), to: logsLink({ host: 'worker-01', name: 'queue-consumer', level: 'error' }), value: num(errNow), delta: signed(errNow - errBefore), tone: errNow > errBefore ? 'bad' : 'good' },
          { label: 'CPU worker-01', to: '/hosts/worker-01', value: pct(cpu), delta: signed(cpu - host.base.cpu, 1, PP()), tone: cpu > 75 ? 'bad' : 'neutral' },
        ],
      },
      { type: 'heading', text: t('ai.mock.oom.whatHappened') },
      {
        type: 'bullets',
        items: [t('ai.mock.oom.bullet1', { min: c.sinceMin, limit: bytesMb(c.memLimitMb) }), t('ai.mock.oom.bullet2'), t('ai.mock.oom.bullet3'), t('ai.mock.oom.bullet4')],
      },
      {
        type: 'verdict',
        title: t('ai.mock.verdict'),
        rows: [
          { area: t('ai.mock.oom.vMemory'), status: 'crit', rating: t('ai.mock.oom.vMemoryRating'), reason: t('ai.mock.oom.vMemoryReason') },
          { area: t('ai.mock.oom.vStability'), status: 'crit', rating: t('ai.mock.oom.vStabilityRating'), reason: t('ai.mock.oom.vStabilityReason', { n: c.restarts, min: c.sinceMin }, c.restarts) },
          { area: t('ai.mock.oom.vHost'), status: 'warn', rating: t('ai.mock.oom.vHostRating'), reason: t('ai.mock.oom.vHostReason', { cpu: pct(cpu, 0) }) },
          { area: t('ai.mock.oom.vNeighbours'), status: 'ok', rating: t('ai.mock.oom.vNeighboursRating'), reason: t('ai.mock.oom.vNeighboursReason') },
        ],
      },
      {
        type: 'text',
        text: t('ai.mock.oom.summary'),
      },
      {
        type: 'next',
        items: [
          { label: t('ai.mock.oom.logsBeforeOom'), to: logsLink({ host: 'worker-01', name: 'queue-consumer', from: String(firstOom - 10 * 60000), to: String(firstOom + 2 * 60000) }) },
          { label: t('ai.mock.moreAttention'), prompt: SUGGESTIONS[0] },
          { label: t('ai.mock.oom.openContainer'), to: '/hosts/worker-01/containers/queue-consumer' },
        ],
      },
    ],
  }
}

// ——— Scenario: fleet summary ———
function triageScenario(tel) {
  const L = logMatrix(tel)
  const points = tel.period.value.points
  const offline = HOSTS.filter((h) => !h.online)
  const problems = allContainers().filter(isProblem)
  const all = () => true
  const errHour = errorsInLast(L, 60, all)
  const errPrev = errorsInLast(L, 60, all, 60)
  const disk = tel.state.series['db-01']?.disk ?? []
  const diskNow = tel.hostValue('db-01', 'disk')
  const forecast = diskModel()
  const byProject = (id) => (s) => s.project?.id === id

  return {
    title: t('ai.mock.triage.title'),
    reasoning: t('ai.mock.triage.reasoning'),
    steps: [
      { kind: 'search', text: t('ai.mock.triage.stepAlerts', { firing: FIRING.length, pending: PENDING.length }), to: '/alerts' },
      { kind: 'metrics', text: t('ai.mock.triage.stepHosts', { online: HOSTS.length - offline.length, total: HOSTS.length }), to: '/hosts' },
      { kind: 'metrics', text: t('ai.mock.triage.stepContainers', { n: problems.length }), to: { path: '/containers', query: { state: 'problems' } } },
      { kind: 'logs', text: t('ai.mock.triage.stepErrors', { n: num(errHour) }), to: logsLink({ level: 'error' }) },
      ...(HAS_TRACES ? [{ kind: 'traces', text: t('ai.mock.triage.stepTraces', { n: num(tracesBetween(Date.now() - 3_600_000, Date.now()).filter((x) => x.spans.some((s) => s.status === 'error')).length) }), to: { path: '/traces', query: { status: 'error' } } }] : []),
    ],
    blocks: [
      {
        type: 'charts',
        items: [
          {
            title: t('ai.mock.triage.errChart'),
            subtitle: t('ai.mock.linesPerPoint'),
            unit: '',
            decimals: 0,
            series: [
              { name: 'Production', values: errorsByPoint(L, points, byProject('prod')) },
              { name: 'Staging', values: errorsByPoint(L, points, byProject('stage')) },
              { name: 'Edge', values: errorsByPoint(L, points, byProject('edge')) },
            ],
            query: 'sum by (project) (rate(log_lines_total{level="error"}[5m]))',
            to: logsLink({ level: 'error' }),
          },
          {
            title: t('ai.mock.triage.diskChart'),
            subtitle: `${t('ai.mock.triage.rootPartition')} · %`,
            unit: '%',
            decimals: 1,
            series: [{ name: t('ai.mock.filled'), values: disk }],
            threshold: { value: 90, label: t('ai.mock.threshold', { v: '90 %' }) },
            max: 100,
            query: 'host_disk_usage_percent{host="db-01"}',
            to: '/hosts/db-01',
          },
        ],
      },
      {
        type: 'metrics',
        title: t('ai.mock.keyMetrics'),
        rows: [
          { label: t('ai.mock.triage.activeAlerts'), to: '/alerts', value: String(FIRING.length), delta: t('ai.mock.triage.pending', { n: PENDING.length }), tone: 'bad' },
          { label: t('ai.mock.triage.offlineHosts'), to: '/hosts', value: String(offline.length), delta: offline.map((h) => h.id).join(', ') || '—', tone: offline.length ? 'bad' : 'good' },
          { label: t('ai.mock.triage.problemContainers'), to: { path: '/containers', query: { state: 'problems' } }, value: String(problems.length), delta: t('ai.mock.triage.outOf', { n: num(allContainers().length) }), tone: 'bad' },
          { label: t('ai.mock.triage.errorsHour'), to: logsLink({ level: 'error' }), value: num(errHour), delta: signed(errHour - errPrev), tone: errHour > errPrev ? 'bad' : 'good' },
        ],
      },
      { type: 'heading', text: t('ai.mock.triage.byUrgency') },
      {
        type: 'bullets',
        items: [
          t('ai.mock.triage.bullet1'),
          t('ai.mock.triage.bullet2', { disk: pct(diskNow, 0), perDay: num(forecast.perDay, 1), days: forecast.daysLeft }),
          t('ai.mock.triage.bullet3'),
          t('ai.mock.triage.bullet4'),
        ],
      },
      {
        type: 'verdict',
        title: t('ai.mock.verdict'),
        rows: [
          { area: 'Production', status: 'crit', rating: t('ai.mock.triage.vProdRating'), reason: t('ai.mock.triage.vProdReason') },
          { area: 'Staging', status: 'warn', rating: t('ai.mock.triage.vStageRating'), reason: t('ai.mock.triage.vStageReason') },
          { area: 'Edge', status: 'warn', rating: t('ai.mock.triage.vEdgeRating'), reason: t('ai.mock.triage.vEdgeReason') },
          { area: t('ai.mock.triage.vHub'), status: 'ok', rating: t('ai.mock.triage.vHubRating'), reason: t('ai.mock.triage.vHubReason') },
        ],
      },
      {
        type: 'text',
        text: `${t('ai.mock.triage.summary', { days: forecast.daysLeft })} ${t('ai.mock.triage.unbound', SOURCES.filter((s) => !s.project).length)}`,
      },
      {
        type: 'next',
        items: [
          { label: SUGGESTIONS[1], prompt: SUGGESTIONS[1] },
          { label: SUGGESTIONS[2], prompt: SUGGESTIONS[2] },
          { label: t('ai.mock.triage.allErrorsHour'), to: logsLink({ level: 'error', from: String(Date.now() - 3600000), to: String(Date.now()) }) },
        ],
      },
    ],
  }
}

// ——— Scenario: db-01 disk ———
// A 14-day growth model: steady growth of data and backups, and 6 days ago
// a replication slot stopped reading, so WAL has not been cleaned since.
function diskModel() {
  const days = 14
  const labels = Array.from({ length: days }, (_, i) => {
    const d = new Date(Date.now() - (days - 1 - i) * 86400000)
    return d.toLocaleDateString(localeTag(), { day: 'numeric', month: 'short' })
  })
  const wal = labels.map((_, i) => Math.round(i < 8 ? 70 + Math.sin(i) * 6 : 70 + (i - 7) * 25))
  const tables = labels.map((_, i) => 552 + i * 5)
  const backups = labels.map((_, i) => 60 + i * 9)
  const total = 2048
  const other = 850 // OS, indexes, temporary files
  const used = labels.map((_, i) => ((wal[i] + tables[i] + backups[i] + other) / total) * 100)
  const now = used.at(-1)
  const perDay = used.at(-1) - used.at(-2)
  return { labels, wal, tables, backups, total, used, now, perDay, daysLeft: Math.floor((100 - now) / perDay) }
}

function diskScenario() {
  const { labels, wal, tables, backups, total, used, now, perDay, daysLeft } = diskModel()
  const walNow = wal.at(-1)

  return {
    title: t('ai.mock.disk.title'),
    reasoning: t('ai.mock.disk.reasoning'),
    steps: [
      { kind: 'metrics', text: t('ai.mock.disk.stepUsage'), to: '/hosts/db-01' },
      { kind: 'metrics', text: t('ai.mock.disk.stepDirs') },
      { kind: 'search', text: t('ai.mock.disk.stepSlots') },
      { kind: 'logs', text: t('ai.mock.disk.stepJournal'), to: logsLink({ host: 'db-01', name: 'journald', level: 'warn' }) },
    ],
    blocks: [
      {
        type: 'charts',
        items: [
          {
            title: t('ai.mock.disk.usageChart'),
            subtitle: `db-01 · / · ${t('ai.mock.disk.days14')}`,
            unit: '%',
            decimals: 1,
            series: [{ name: t('ai.mock.filled'), values: used.map((v) => +v.toFixed(1)) }],
            labels,
            threshold: { value: 90, label: t('ai.mock.threshold', { v: '90 %' }) },
            max: 100,
            query: 'host_disk_usage_percent{host="db-01"}',
            to: '/hosts/db-01',
          },
          {
            title: t('ai.mock.disk.walChart'),
            subtitle: `db-01 · ${t('ai.mock.gb')}`,
            unit: t('ai.mock.gb'),
            decimals: 0,
            series: [
              { name: 'pg_wal', values: wal },
              { name: t('ai.mock.disk.tables'), values: tables },
              { name: t('ai.mock.disk.backups'), values: backups },
            ],
            labels,
            to: '/hosts/db-01',
          },
        ],
      },
      {
        type: 'metrics',
        title: t('ai.mock.keyMetrics'),
        rows: [
          { label: t('ai.mock.disk.used'), to: '/hosts/db-01', value: pct(now), delta: t('ai.mock.disk.in7d', { delta: signed(now - used.at(-8), 1, PP()) }), tone: 'bad' },
          { label: t('ai.mock.disk.perDay'), to: '/hosts/db-01', value: `${num(perDay, 1)}${PP()}`, delta: `~${t('ai.mock.gbValue', { n: num((perDay / 100) * total) })}`, tone: 'bad' },
          { label: t('ai.mock.disk.runsOut'), to: '/hosts/db-01', value: t('ai.mock.disk.daysLeft', { n: daysLeft }), delta: t('ai.mock.disk.atCurrentRate'), tone: 'bad' },
          { label: t('ai.mock.disk.walSize'), to: '/hosts/db-01', value: t('ai.mock.gbValue', { n: walNow }), delta: signed(Math.round(((walNow - wal[7]) / wal[7]) * 100), 0, ' %'), tone: 'bad' },
        ],
      },
      { type: 'heading', text: t('ai.mock.disk.whatsGoingOn') },
      {
        type: 'bullets',
        items: [t('ai.mock.disk.bullet1'), t('ai.mock.disk.bullet2', { wal: walNow }), t('ai.mock.disk.bullet3'), t('ai.mock.disk.bullet4', { size: Math.round(backups.at(-1)) })],
      },
      {
        type: 'verdict',
        title: t('ai.mock.verdict'),
        rows: [
          { area: 'WAL', status: 'crit', rating: t('ai.mock.disk.vWalRating'), reason: t('ai.mock.disk.vWalReason') },
          { area: t('ai.mock.disk.vSpace'), status: 'crit', rating: t('ai.mock.disk.daysLeft', { n: daysLeft }), reason: t('ai.mock.disk.vSpaceReason') },
          { area: t('ai.mock.disk.vBackups'), status: 'warn', rating: t('ai.mock.disk.vBackupsRating'), reason: t('ai.mock.disk.vBackupsReason') },
          { area: t('ai.mock.disk.vData'), status: 'ok', rating: t('ai.mock.disk.vDataRating'), reason: t('ai.mock.disk.vDataReason') },
        ],
      },
      {
        type: 'text',
        text: t('ai.mock.disk.summary', { free: walNow - 70 }),
      },
      {
        type: 'next',
        items: [
          { label: t('ai.mock.disk.journal'), to: logsLink({ host: 'db-01', type: 'system' }) },
          { label: t('ai.mock.moreAttention'), prompt: SUGGESTIONS[0] },
          { label: t('ai.mock.disk.openHost'), to: '/hosts/db-01' },
        ],
      },
    ],
  }
}

// ——— A question the demo has no ready answer for ———
function fallbackScenario(_tel, text) {
  return {
    title: text.length > 42 ? `${text.slice(0, 40)}…` : text,
    reasoning: t('ai.mock.fallback.reasoning'),
    steps: [],
    blocks: [
      {
        type: 'text',
        text: t('ai.mock.fallback.text', {
          hosts: t('ai.mock.fallback.hosts', HOSTS.length),
          alerts: t('ai.mock.fallback.alerts', ALERTS.filter((a) => a.state === 'firing').length),
        }),
      },
      { type: 'next', items: SUGGESTIONS.map((s) => ({ label: s, prompt: s })) },
    ],
  }
}

const READY = { attention: triageScenario, restarts: oomScenario, containers: oomScenario, disk: diskScenario, disks: diskScenario }
// Question keywords in Russian, Ukrainian and English
const MATCHERS = [
  { test: /queue|consumer|oom|рестарт|перезапус|restart|worker-01|память|памят|пам['ʼ’]?ят|memory/i, build: oomScenario },
  { test: /диск|disk|db-01|мест[оа]|місц|space|storage|postgres|wal/i, build: diskScenario },
  {
    test: /внимани|уваг|attention|гори|firing|проблем|problem|issue|алерт|alert|сводк|зведенн|summary|статус|status|что происходит|що відбувається|what'?s (going on|happening)|как дела|як справи|всё ли|все ли|чи все|инцидент|інцидент|incident/i,
    build: triageScenario,
  },
]

/** Answer to a question: a fitting scenario or an honest "I can't do that yet" */
export function answerFor(text, tel) {
  // The scenarios are about the full fleet: without its hosts there is nothing to talk about
  if (!hostById('worker-01')) return fallbackScenario(tel, text)
  // The suggestion is recognized in any language, other words in those that are in MATCHERS
  const ready = Object.entries(READY).find(([key]) => t(`ai.suggest.${key}`) === text.trim())?.[1]
  const build = ready ?? MATCHERS.find((x) => x.test.test(text))?.build
  return (build ?? ((all) => fallbackScenario(all, text)))(tel)
}

/** Options for @ mentions: hosts, containers, services */
export function mentionOptions() {
  const hosts = HOSTS.map((h) => ({ value: h.id, kind: t('ai.mention.host') }))
  const names = [...new Set(allContainers().map((c) => c.name))].map((n) => ({ value: n, kind: t('ai.mention.container') }))
  const services = LOG_SOURCES.filter((s) => s.type === 'service').map((s) => ({ value: s.name, kind: t('ai.mention.service') }))
  return [...hosts, ...names, ...services]
}

