import { computed, reactive, watch } from 'vue'
import { t } from '@/i18n'
import { demoName } from '@/lib/people'
import { useTelemetry } from '@/composables/useTelemetry'
import { HOSTS, SOURCES } from '@/data/mock'
import { EXTRA_SOURCES, KINDS, SEED_TOKENS, SOURCE_DETAILS } from '@/data/sourcesMock'
import { noiseAt, seeded } from '@/lib/random'

// Telemetry sources: everything that sends data besides Kazami agents.
// Settings (project assignment, name, tags, filters, pause) and ingest keys
// are stored in localStorage; the ingest rate is computed from the chart period.

export const STALE_MIN = 10
export const ME = demoName('danil')

// ——— Storage ———
const KEY = 'kazami:sources:v1'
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

// ——— Series filters ———
// drop_metric: do not accept metrics whose name matches the pattern (* is any characters)
// drop_label: remove a label from all metrics (series with different values are merged)
export const RULE_TYPES = [
  { value: 'drop_metric', label: t('sources.ruleTypes.dropMetric') },
  { value: 'drop_label', label: t('sources.ruleTypes.dropLabel') },
]
const glob = (pattern) => new RegExp(`^${pattern.trim().replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '.*')}$`)
export function ruleMatches(rule, family) {
  if (!rule.pattern?.trim()) return false
  if (rule.type === 'drop_metric') {
    try {
      return glob(rule.pattern).test(family.name)
    } catch {
      return false
    }
  }
  return family.labels.includes(rule.pattern.trim())
}
/** How many series a metric will keep after the filters */
export function effectiveSeries(family, rules) {
  let n = family.series
  for (const r of rules ?? []) {
    if (r.enabled === false || !ruleMatches(r, family)) continue
    if (r.type === 'drop_metric') return 0
    n = Math.ceil(n / (family.heavy?.[r.pattern.trim()] ?? 1))
  }
  return n
}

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

let derived = null
function build(tel) {
  const sources = computed(() => {
    const now = Date.now()
    return [...baseList(), ...state.added.map(localized)]
      .filter((s) => !state.rejected.includes(s.id))
      .map((s) => {
        const o = state.overrides[s.id] ?? {}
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
              : s.scrape?.lastError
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
          spansPerSec: s.spansPerSec ?? 0,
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
          const k = shape(i, 0.35)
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

const override = (id) => (state.overrides[id] ??= {})

export function useSources() {
  const tel = useTelemetry()
  derived ??= build(tel)

  return {
    state,
    ...derived,
    byId: (id) => derived.sources.value.find((s) => s.id === id) ?? null,

    bind(id, { project, name, tags }) {
      const o = override(id)
      o.project = project
      if (name != null) o.name = name
      if (tags != null) o.tags = tags
    },
    update(id, patch) {
      Object.assign(override(id), patch)
    },
    setPaused(id, paused) {
      const o = override(id)
      o.paused = paused
      o.pausedAt = paused ? Date.now() : undefined
    },
    reject(id) {
      if (!state.rejected.includes(id)) state.rejected.push(id)
    },
    remove(id) {
      const i = state.added.findIndex((s) => s.id === id)
      if (i >= 0) state.added.splice(i, 1)
      else if (!state.rejected.includes(id)) state.rejected.push(id)
      delete state.overrides[id]
    },
    restoreRejected() {
      state.rejected.splice(0)
    },
    saveRules(id, rules) {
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

    resetToSeeds() {
      Object.assign(state, seeds())
    },
    KINDS,
  }
}
