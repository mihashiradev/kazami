// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { mayIn } from './alertList'
import { useAuth } from './auth'
import { containerList, hostList, hosts } from './fleet'
import { INSTANCE } from './instance'
import { useIngestKeys } from './ingestKeys'
import { useMetrics } from './metrics'
import { useProjects } from './projects'
import { serviceRows, useServiceRows } from './serviceList'
import { sourceList as list } from './sourceList'
import { useTimeRange } from '@/composables/useTimeRange'
import { groupOf, scrapeContainers } from '@/lib/exporters'
import { axisLabels, sleep } from '@/lib/time'

// Hub sources: who sends data, project assignment, pause, filters, scraping and syslog
const auth = useAuth()
const time = useTimeRange()
const metrics = useMetrics()
const { projects } = useProjects()
const params = () => ({ org: auth.org.value?.slug ?? '' })
const at = (id) => ({ ...params(), id })
const MIN = 60_000

// Ingest rate for the selected period: the hub itself counts points and lines of each source
const rateData = shallowRef({ times: /** @type {number[]} */ ([]), points: /** @type {Record<string, (number | null)[]>} */ ({}), lines: /** @type {Record<string, (number | null)[]>} */ ({}), spans: /** @type {Record<string, (number | null)[]>} */ ({}) })
let rateUsers = 0
let rateRound = 0
async function loadRates() {
  const r = time.range.value
  const mine = ++rateRound
  const window = `${Math.max(60, r.step / 1000)}s`
  const of = async (metric) => {
    const res = await metrics.run(`sum by (source_id) (rate(${metric}[${window}]))`, r).catch(() => null)
    return { times: res?.times ?? [], by: Object.fromEntries((res?.series ?? []).map((s) => [s.labels.source_id, s.values])) }
  }
  const [points, lines, spans] = await Promise.all([of('source_points_total'), of('source_lines_total'), of('source_spans_total')])
  if (mine === rateRound) rateData.value = { times: [points, lines, spans].find((x) => x.times.length)?.times ?? [], points: points.by, lines: lines.by, spans: spans.by }
}
watch([() => time.range.value.id, () => time.state.now, () => auth.org.value?.id], () => rateUsers && loadRates())

const last = (values) => values?.findLast((v) => v != null) ?? 0

/** A source in the form the screens show it */
function sourceOf(s) {
  const seen = s.lastSeen ? Date.parse(s.lastSeen) : null
  const points = rateData.value.points[s.id]
  const lines = rateData.value.lines[s.id]
  const spans = rateData.value.spans[s.id]
  const service = s.resource['service.name']
  return {
    ...s,
    status: s.state,
    tags: s.tags,
    token: s.key,
    lastMin: seen == null ? 1e6 : Math.max(0, Math.round((Date.now() - seen) / MIN)),
    firstSeen: s.firstSeen ?? s.createdAt,
    paused: s.state === 'paused',
    rawSeries: s.series,
    pointsPerSec: last(points),
    linesPerSec: last(lines),
    spansPerSec: last(spans),
    via: s.scrape?.host ? [s.scrape.host] : undefined,
    interval: s.scrape?.intervalS ?? null,
    scrape: s.scrape && { ...s.scrape, timeout: s.scrape.timeoutS, durationMs: s.scrape.lastMs },
    logs: s.signals.includes('logs') ? { services: service ? [service] : [], linesPerSec: last(lines) } : undefined,
    traces: s.signals.includes('traces') ? { services: service ? [service] : [] } : undefined,
    families: [],
  }
}

const sources = computed(() => list.items.value.filter((s) => s.state !== 'rejected').map(sourceOf))

/** Services the source reports on */
export function useSourceServices(id) {
  useServiceRows()
  return computed(() => serviceRows.value.filter((s) => s.sources.some((x) => x.id === id())))
}

/** Source metrics: loaded when its page is open */
export function useFamilies(id) {
  const items = shallowRef(/** @type {any[]} */ ([]))
  const cut = ref(false)
  const failed = ref('')
  let round = 0
  async function load() {
    const mine = ++round
    if (!id()) return
    try {
      const res = await api('get', '/orgs/{org}/sources/{id}/families', { params: at(id()) })
      if (mine !== round) return
      items.value = res.items.map((f) => {
        // A "heavy" label: it has so many values that it multiplies series
        const heavy = Object.fromEntries(Object.entries(f.labels).filter(([, n]) => n >= 50 && n * 10 >= f.series))
        return { name: f.name, type: f.type, help: f.help, series: f.series, labels: Object.keys(f.labels).sort(), heavy: Object.keys(heavy).length ? heavy : null }
      })
      cut.value = res.cut
      failed.value = ''
    } catch (e) {
      if (mine === round) failed.value = e.text ?? String(e)
    }
  }
  watch(id, load, { immediate: true })
  watch(() => time.state.now, load)
  onScopeDispose(() => round++)
  return { items, cut, failed, reload: load }
}

/** What agents can scrape: hosts with the reason why not, and their containers */
export function useScrapeTargets() {
  hostList.use()
  containerList.use()
  return {
    hosts: computed(() => hosts.value.filter((h) => mayIn('sources', h.project, 'write')).map((h) => ({ name: h.name, project: h.project, reason: { on: '', off: 'off' }[h.scrape] ?? 'old', programs: h.programs }))),
    containers: computed(() => scrapeContainers(
      containerList.items.value.filter((c) => !c.removedAt).map((c) => ({ host: c.host, group: groupOf(c.name, c.compose, c.service), image: c.image, ports: c.ports.filter((p) => p.protocol === 'tcp').map((p) => p.container) })),
    )),
  }
}

const patch = (id, body) => api('patch', '/orgs/{org}/sources/{id}', { params: at(id), body }).finally(list.read)

/** rates: load the ingest rate for the period; source pages need it, the menu does not */
export function useSources({ rates = false } = {}) {
  list.use()
  if (rates) {
    rateUsers++
    onScopeDispose(() => rateUsers--)
    loadRates()
  }
  const keys = useIngestKeys()
  return {
    sources,
    ready: list.ready,
    failed: list.failed,
    rates: computed(() => {
      const n = rateData.value.times.length
      const empty = Array(n).fill(null)
      return Object.fromEntries(sources.value.map((s) => [s.id, { points: rateData.value.points[s.id] ?? empty, lines: rateData.value.lines[s.id] ?? empty, spans: rateData.value.spans[s.id] ?? empty }]))
    }),
    timeline: computed(() => ({ points: rateData.value.times.length, axis: axisLabels(rateData.value.times) })),
    counts: computed(() => {
      const c = { all: 0, ok: 0, unknown: 0, stale: 0, error: 0, paused: 0, revoked: 0 }
      for (const s of sources.value) (c.all++, c[s.status]++)
      return c
    }),
    rejectedCount: computed(() => list.items.value.filter((s) => s.state === 'rejected').length),
    totals: computed(() => ({
      points: sources.value.reduce((a, s) => a + s.pointsPerSec, 0),
      lines: sources.value.reduce((a, s) => a + s.linesPerSec, 0),
      spans: sources.value.reduce((a, s) => a + s.spansPerSec, 0),
      series: sources.value.reduce((a, s) => a + s.series, 0),
    })),
    agents: computed(() => ({ total: hosts.value.length, online: hosts.value.filter((h) => h.online).length })),
    tokenUsage: computed(() => {
      const out = {}
      for (const s of sources.value) if (s.token) (out[s.token.id] ??= []).push(s)
      return out
    }),
    byId: (id) => sources.value.find((s) => s.id === id) ?? null,
    projects,
    projectById: (id) => projects.value.find((p) => p.id === id) ?? null,
    keys,

    // Rights
    canEdit: (s) => mayIn('sources', s.project, 'write'),
    canAdd: computed(() => projects.value.some((p) => mayIn('sources', p.id, 'write'))),
    canOrg: computed(() => auth.allowed('sources', 'write')),
    /** Where a new source can be connected */
    targets: computed(() => projects.value.filter((p) => mayIn('sources', p.id, 'write'))),

    endpoints: computed(() => ({ url: INSTANCE.publicUrl.replace(/\/$/, ''), ...INSTANCE.endpoints })),

    bind: (id, { project, name, tags }) => patch(id, { project, name, tags }),
    update: (id, body) => patch(id, body),
    setPaused: (id, paused) => patch(id, { paused }),
    saveRules: (id, rules) => patch(id, { rules }),
    reject: (id) => api('post', '/orgs/{org}/sources/{id}/reject', { params: at(id) }).finally(list.read),
    remove: (id) => api('delete', '/orgs/{org}/sources/{id}', { params: at(id) }).finally(list.read),
    restoreRejected: () => api('post', '/orgs/{org}/sources/restore', { params: params() }).finally(list.read),
    /** Add a scrape target or a syslog sender */
    async addSource(body) {
      const s = await api('post', '/orgs/{org}/sources', { params: params(), body })
      await list.read()
      return s
    },
    scrapeNow: (id) => api('post', '/orgs/{org}/sources/{id}/scrape', { params: at(id) }).finally(list.read),
    checkTarget: (body) => api('post', '/orgs/{org}/sources/check', { params: params(), body }),
    reload: list.read,
    /** Waits for the first data: source is a source id, otherwise a new source of the key key after since */
    async waitFor({ source, key, since, signal }) {
      while (!signal?.aborted) {
        await list.read()
        const found = source
          ? sources.value.find((s) => s.id === source && s.lastSeen)
          : sources.value.find((s) => s.token?.id === key && Date.parse(s.createdAt) >= since - 5000)
        if (found) return found
        await sleep(2000)
      }
      return null
    },
    /** Waits until the agent reads the target: it learns about it with its next report. skip is how many replies still come from the old settings */
    async waitScrape(id, { signal, skip = 0 }) {
      let last = sources.value.find((s) => s.id === id)?.scrape?.lastAt
      while (!signal?.aborted) {
        await sleep(2000)
        await list.read()
        const found = sources.value.find((s) => s.id === id)
        if (!found?.scrape) return null
        if (found.scrape.lastAt === last) continue
        last = found.scrape.lastAt
        if (!found.scrape.lastCode || skip-- <= 0) return found
      }
      return null
    },
    getSettings: () => api('get', '/orgs/{org}/sources/settings', { params: params() }),
    setSyslogUnknown: (syslogUnknown) => api('put', '/orgs/{org}/sources/settings', { params: params(), body: { syslogUnknown } }),
  }
}
