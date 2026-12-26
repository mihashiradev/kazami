import { computed, reactive, ref, watch } from 'vue'
import { t } from '@/i18n'
import { demoName } from '@/lib/people'
import { useTelemetry } from '@/composables/useTelemetry'
import { HOSTS, HUB, PROJECTS, SOURCES } from '@/data/mock'
import { EXTRA_SOURCES, KINDS, SEED_TOKENS, SOURCE_DETAILS } from '@/data/sourcesMock'
import { useIngestKeys } from './ingestKeys'
import { amountKey } from '@/data/amountMock'
import { useServices } from './services'
import { projectById } from '@/data/fleetMock'
import { allContainers } from '@/data/containerRowsMock'
import { groupOf, scrapeContainers } from '@/lib/exporters'
import { effectiveSeries } from '@/lib/sources'
import { hash, noiseAt, seeded } from '@/lib/random'
import { sleep } from '@/lib/time'

// The same sources as in hub/sources.js, on demo data.
// Settings (project assignment, name, tags, filters, pause) and ingest keys
// are stored in localStorage; the ingest rate is computed from the chart period.

export const STALE_MIN = 10
const ME = demoName('danil')

// ——— Storage ———
const KEY = amountKey('kazami:sources:v1')
function seeds() {
  return {
    overrides: {}, // id → { project, name, tags, paused, rules: [] }
    added: [], // sources connected through the wizard
    rejected: [], // ids of unknown sources that have been rejected
    tokens: SEED_TOKENS.map((tk) => ({ ...tk, revoked: false })),
  }
}
function load() {
  try {
    const raw = window.localStorage.getItem(KEY)
    if (raw) {
      const saved = { ...seeds(), ...JSON.parse(raw) }
      // Names of the initial keys, in the current interface language
      for (const tk of saved.tokens) {
        const seed = SEED_TOKENS.find((x) => x.id === tk.id)
        if (seed) tk.name = seed.name
      }
      return saved
    }
  } catch {
    /* start from the initial settings */
  }
  return seeds()
}
const state = reactive(load())
watch(
  () => state,
  (s) => {
    try {
      window.localStorage.setItem(KEY, JSON.stringify(s))
    } catch {
      /* not saved: lasts until reload */
    }
  },
  { deep: true },
)

let seq = 0
export const uid = (p) => `${p}${Date.now().toString(36)}${(++seq).toString(36)}`


// ——— Building the list ———
const KIND_OF = { otlp: 'otlp', prometheus: 'scrape', syslog: 'syslog' }
function baseList() {
  return [...SOURCES, ...EXTRA_SOURCES].map((s) => {
    const d = SOURCE_DETAILS[s.id] ?? {}
    return { ...s, ...d, kind: d.kind ?? KIND_OF[s.protocol] ?? 'otlp', families: d.families ?? [], resource: d.resource ?? {} }
  })
}

// Metric descriptions are in the current language, even for sources saved earlier
const HELP = {}
for (const d of Object.values(SOURCE_DETAILS)) for (const fam of d.families ?? []) HELP[fam.name] ??= fam.help
const localized = (s) => ({ ...s, families: (s.families ?? []).map((fam) => (HELP[fam.name] ? { ...fam, help: HELP[fam.name] } : fam)) })

// Sources that appeared together with service metrics: like the services, they live until reload
const fromServices = reactive([])
const LIKE = { postgres: 'postgres-db-01', mysql: 'mysql-web-02', redis: 'redis-cache-01', nginx: 'nginx-prod' }
export function addServiceSource({ id, name, type, project, scrape, via }) {
  const like = SOURCE_DETAILS[LIKE[type]]
  fromServices.push({
    ...localized(like), id, name, project, via, protocol: 'prometheus', signals: ['metrics'], lastMin: 0, tags: [type], addedAt: Date.now(),
    ...polled({ name }, scrape),
    firstSeen: new Date().toISOString().slice(0, 10), via,
  })
}

let derived = null
function build(tel) {
  const sources = computed(() => {
    const now = Date.now()
    return [...baseList(), ...fromServices, ...state.added.map(localized)]
      .filter((s) => !state.rejected.includes(s.id))
      .map((base) => {
        const o = state.overrides[base.id] ?? {}
        const s = o.scrape ? { ...base, ...polled({ ...base, name: o.name ?? base.name }, o.scrape) } : base
        const project = 'project' in o ? o.project : s.project
        const rules = o.rules ?? []
        const series = s.families.reduce((sum, fam) => sum + effectiveSeries(fam, rules), 0)
        const rawSeries = s.families.reduce((sum, fam) => sum + fam.series, 0)
        const token = state.tokens.find((tk) => tk.id === s.token) ?? null
        // A revoked key: the source is no longer accepted
        const cut = token?.revoked ? Math.max(0, Math.round((now - token.revokedAt) / 60000)) : null
        const lastMin = cut ?? (s.addedAt ? 0 : s.lastMin)
        const paused = !!o.paused
        const status = paused
          ? 'paused'
          : token?.revoked
            ? 'revoked'
            : lastMin > STALE_MIN
              ? 'stale'
              : s.scrape?.lastError || s.scrape?.lastCode
                ? 'error'
                : !project
                  ? 'unknown'
                  : 'ok'
        return {
          ...s,
          name: o.name ?? s.name,
          tags: o.tags ?? s.tags ?? [],
          project,
          rules,
          paused,
          lastMin,
          status,
          token,
          series,
          rawSeries,
          pointsPerSec: s.interval ? series / s.interval : 0,
          linesPerSec: s.logs?.linesPerSec ?? 0,
          spansPerSec: s.traces?.spansPerSec ?? 0,
        }
      })
  })

  // Ingest rate over time: points/s and lines/s for every chart point.
  // A source that went silent or is paused gives an empty tail.
  const rates = computed(() => {
    void tel.state.anchor
    const p = tel.period.value
    const out = {}
    for (const s of sources.value) {
      const silentFrom = s.paused ? (state.overrides[s.id]?.pausedAt ?? Date.now()) : Date.now() - s.lastMin * 60000
      const born = s.addedAt ?? -Infinity
      const rnd = seeded(s.id)
      const phase = rnd() * Math.PI * 2
      const shape = (i, amp) => {
        const ts = tel.timeAt(i)
        if (ts > silentFrom + 60000 || ts < born) return null
        const wave = 1 + amp * Math.sin((i / p.points) * Math.PI * 2 * p.cycles + phase)
        return Math.max(0, wave * (1 + noiseAt(s.id, i) * 0.16))
      }
      out[s.id] = {
        points: Array.from({ length: p.points }, (_, i) => {
          const k = shape(i, 0.05)
          return k == null || !s.pointsPerSec ? (k == null ? null : 0) : s.pointsPerSec * k
        }),
        lines: Array.from({ length: p.points }, (_, i) => {
          const k = shape(i, 0.35)
          return k == null || !s.linesPerSec ? (k == null ? null : 0) : s.linesPerSec * k
        }),
        spans: Array.from({ length: p.points }, (_, i) => {
          const k = shape(i, 0.25)
          return k == null || !s.spansPerSec ? (k == null ? null : 0) : s.spansPerSec * k
        }),
      }
    }
    return out
  })

  const counts = computed(() => {
    const c = { all: 0, ok: 0, unknown: 0, stale: 0, error: 0, paused: 0, revoked: 0 }
    for (const s of sources.value) {
      c.all++
      c[s.status]++
    }
    return c
  })

  const totals = computed(() => {
    const live = sources.value.filter((s) => !['stale', 'paused', 'revoked'].includes(s.status))
    return {
      points: live.reduce((a, s) => a + s.pointsPerSec, 0),
      lines: live.reduce((a, s) => a + s.linesPerSec, 0),
      spans: live.reduce((a, s) => a + s.spansPerSec, 0),
      series: sources.value.filter((s) => s.status !== 'paused').reduce((a, s) => a + s.series, 0),
    }
  })

  // Kazami agents are for the summary: they are sources too, but live in "Hosts"
  const agents = computed(() => ({ total: HOSTS.length, online: HOSTS.filter((h) => h.online).length }))

  const tokenUsage = computed(() => {
    const out = {}
    for (const s of sources.value) if (s.token) (out[s.token.id] ??= []).push(s)
    return out
  })

  return { sources, rates, counts, totals, agents, tokenUsage }
}

/** Scrape settings, as the hub would return them */
function polled(s, x) {
  const addr = new URL(x.url.replace(/^\w+:/, 'http:')).host
  const port = addr.split(':')[1]
  return {
    addr, via: x.host ? [x.host] : undefined, interval: x.intervalS,
    scrape: { url: x.url, timeout: x.timeoutS ?? 10, durationMs: 34, container: x.container ?? '', labeled: !!s.scrape?.labeled, auth: x.auth ?? 'none', username: x.username ?? '', hasSecret: !!x.auth && x.auth !== 'none' && !x.secretFile, type: x.type ?? '', tls: !!x.tls, secretFile: x.secretFile ?? '', lastAt: x.at, lastCode: x.host && port === '9999' ? 'refused' : '', lastError: '' },
    resource: { job: s.name, ...(!x.container && { instance: addr }) },
  }
}

/** What agents can scrape: on one host the agent is old, on another scraping is forbidden */
export function useScrapeTargets() {
  const REASONS = { 'rpi-gw': 'old', 'edge-sg-1': 'off' }
  const boxes = scrapeContainers(allContainers().map((c) => ({ host: c.host, group: groupOf(c.name, c.compose, c.service), image: c.image, ports: (c.ports ?? []).map((p) => Number(String(p).split(':').at(-1))).filter(Boolean) })))
  return { hosts: computed(() => HOSTS.map((h) => ({ name: h.id, project: h.project, reason: REASONS[h.id] ?? '', programs: h.id === 'rpi-gw' ? [] : Object.keys(LIKE) }))), containers: computed(() => boxes) }
}

const override = (id) => (state.overrides[id] ??= {})

export function useSources() {
  const tel = useTelemetry()
  derived ??= build(tel)

  return {
    state,
    ...derived,
    byId: (id) => derived.sources.value.find((s) => s.id === id) ?? null,

    async bind(id, { project, name, tags }) {
      const o = override(id)
      o.project = project
      if (name != null) o.name = name
      if (tags != null) o.tags = tags
    },
    async update(id, patch) {
      if (patch.scrape) patch = { ...patch, scrape: { ...patch.scrape, at: new Date().toISOString() } }
      Object.assign(override(id), patch)
    },
    async setPaused(id, paused) {
      const o = override(id)
      o.paused = paused
      o.pausedAt = paused ? Date.now() : undefined
    },
    async reject(id) {
      if (!state.rejected.includes(id)) state.rejected.push(id)
    },
    async remove(id) {
      const i = state.added.findIndex((s) => s.id === id)
      if (i >= 0) state.added.splice(i, 1)
      else if (!state.rejected.includes(id)) state.rejected.push(id)
      delete state.overrides[id]
    },
    async restoreRejected() {
      state.rejected.splice(0)
    },
    async saveRules(id, rules) {
      override(id).rules = rules
    },
    addSource(src) {
      state.added.push({ ...src, addedAt: Date.now() })
    },

    // Ingest keys
    createToken({ name, project }) {
      const alphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789'
      const rnd = seeded(`${name}${Date.now()}`)
      const body = Array.from({ length: 32 }, () => alphabet[Math.floor(rnd() * alphabet.length)]).join('')
      const secret = `kz_ing_${body}`
      const token = { id: uid('tk'), name, project, prefix: secret.slice(0, 11), createdAt: new Date().toISOString().slice(0, 10), lastUsedMin: null, revoked: false, createdBy: ME }
      state.tokens.unshift(token)
      return { token, secret }
    },
    revokeToken(id) {
      const tk = state.tokens.find((x) => x.id === id)
      if (tk) {
        tk.revoked = true
        tk.revokedAt = Date.now()
      }
    },
    removeToken(id) {
      const i = state.tokens.findIndex((x) => x.id === id)
      if (i >= 0) state.tokens.splice(i, 1)
    },

    ready: ref(true),
    failed: ref(''),
    rejectedCount: computed(() => state.rejected.length),
    timeline: computed(() => ({ points: tel.period.value.points, axis: tel.axisLabels.value })),
    projects: computed(() => PROJECTS),
    projectById,
    get keys() {
      return useIngestKeys()
    },
    canEdit: () => true,
    canAdd: ref(true),
    canOrg: ref(true),
    targets: computed(() => PROJECTS),
    endpoints: computed(() => ({ url: HUB.url, otlpGrpc: HUB.otlpGrpc, otlpHttp: HUB.otlpHttp, remoteWrite: `${HUB.url}/api/v1/write`, syslog: `${HUB.url.replace(/^https?:\/\//, '')}:514` })),
    reload: async () => {},
    /** Scrape the target now */
    async scrapeNow(id) {
      await sleep(700)
      const s = derived.sources.value.find((x) => x.id === id)
      return { ok: true, status: 200, durationMs: Math.round(s.scrape.durationMs * (0.85 + Math.random() * 0.3)), samples: s.rawSeries, metrics: s.families.length, error: '' }
    },
    /** Target check in the wizard: port 9999 "does not respond", the rest respond */
    async checkTarget({ scrape }) {
      await sleep(900)
      if (/:9999\b/.test(scrape.url)) return { ok: false, status: 0, durationMs: 3, samples: 0, metrics: 0, error: 'dial tcp: connect: connection refused' }
      const r = seeded(hash(scrape.url))
      return { ok: true, status: 200, durationMs: 40 + Math.round(r() * 300), metrics: 24 + Math.round(r() * 60), samples: 180 + Math.round(r() * 1400), error: '' }
    },
    async getSettings() {
      return { syslogHere: true, syslogUnknown: state.syslogUnknown !== false }
    },
    async setSyslogUnknown(on) {
      state.syslogUnknown = on
      return { syslogHere: true, syslogUnknown: on }
    },
    /** Add a scrape target or a syslog sender: in the demo data arrives at once */
    async addSource(body) {
      const tpl = SOURCE_DETAILS[TEMPLATE[body.kind]]
      const scrape = body.kind === 'scrape'
      const addr = scrape ? body.scrape.url.replace(/^https?:\/\//, '').split('/')[0] : (body.senders[0] ?? '10.0.4.10').split('/')[0]
      const source = {
        id: uid('src-'), name: body.name, protocol: scrape ? 'prometheus' : 'syslog', addr, project: body.project, signals: scrape ? ['metrics'] : ['logs'], lastMin: 0, tags: body.tags ?? [],
        kind: body.kind, transport: scrape ? 'HTTP' : 'UDP 514', interval: scrape ? body.scrape.intervalS : null, version: tpl.version, firstSeen: new Date().toISOString().slice(0, 10), token: null,
        logs: scrape ? undefined : { services: [], linesPerSec: 2 }, senders: body.senders ?? [],
        resource: { 'host.name': body.name }, families: scrape ? tpl.families : [],
        ...(scrape && { ...polled(body, body.scrape), version: '' }),
      }
      state.added.push({ ...source, addedAt: Date.now() })
      return source
    },
    /** The agent on the host learns about the target with its next report; port 9999 does not respond in the demo */
    async waitScrape(id) {
      await sleep(3200)
      return derived.sources.value.find((s) => s.id === id) ?? null
    },
    /** Waits for the first data: source is the id of a known source, otherwise a new source of the key */
    async waitFor({ kind, key, project, source: known }) {
      await sleep(2600)
      if (known) return derived.sources.value.find((s) => s.id === known) ?? null
      const tpl = SOURCE_DETAILS[TEMPLATE[kind]]
      const r = seeded(`${kind}${Date.now()}`)
      const source = {
        id: uid('src-'), name: kind === 'otlp' ? 'otel-collector' : 'prometheus', protocol: kind === 'otlp' ? 'otlp' : 'prometheus', addr: `10.0.${4 + Math.floor(r() * 4)}.${10 + Math.floor(r() * 200)}`,
        project, signals: kind === 'otlp' ? ['metrics', 'logs', 'traces'] : ['metrics'], lastMin: 0, tags: [], kind, transport: 'HTTP', interval: tpl.interval, version: tpl.version,
        firstSeen: new Date().toISOString().slice(0, 10), token: key, logs: kind === 'otlp' ? { services: [], linesPerSec: 6 } : undefined, traces: kind === 'otlp' ? { services: [], spansPerSec: 4 } : undefined, resource: tpl.resource, families: tpl.families,
      }
      state.added.push({ ...source, addedAt: Date.now() })
      return source
    },
    KINDS,
  }
}

const TEMPLATE = { otlp: 'otel-stage', scrape: 'node-exporter-192-168-1-40', remote_write: 'alloy-lab', syslog: 'syslog-office' }

/** Services the source reports on */
export function useSourceServices(id) {
  const { rows } = useServices()
  return computed(() => rows.value.filter((s) => s.source === id() || s.told?.source === id()))
}

/** Source metrics */
export function useFamilies(id) {
  const src = useSources()
  return { items: computed(() => src.byId(id())?.families ?? []), cut: ref(false), failed: ref(''), reload: async () => {} }
}
