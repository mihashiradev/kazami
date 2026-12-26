import { computed, ref } from 'vue'
import { PROJECTS } from '@/data/mock'
import { projectById } from '@/data/fleetMock'
import { EXTRA_SERVICES } from '@/data/servicesMock'
import { traceById, tracesBetween } from '@/data/tracesMock'
import { useSettings } from '@/composables/useSettings'
import { useTelemetry } from '@/composables/useTelemetry'
import { normalize } from '@/lib/format'
import { clipWindow } from '@/lib/logFields'
import { LOG_SOURCES, PERIOD_MIN, logMatrix, scanLogs } from '@/lib/logStore'
import { BUCKETS } from '@/lib/traces'
import { t } from '@/i18n'

// Traces on demo data. The shape is the same as in hub/traces.js
const MS = 1e6
const PAGE = 50

const { state: settings } = useSettings()
export const tracesOn = computed(() => settings.data.traces !== false)

const refOf = (x, s) => ({ id: s.id, service: s.service, name: s.name, kind: s.kind, status: s.status, start: x.start + s.offset / MS, took: s.took, project: projectById(s.project) ?? null })
const isEntry = (s) => !s.parentId || s.kind === 'server' || s.kind === 'consumer'

const TIME = { us: 1e-3, µs: 1e-3, ms: 1, s: 1000, m: 60_000, h: 3_600_000 }
const COMPARE = { '>=': (a, b) => a >= b, '<=': (a, b) => a <= b, '>': (a, b) => a > b, '<': (a, b) => a < b }
const FIELDS = { duration: (s) => s.took / MS, service: (s) => s.service, name: (s) => s.name, kind: (s) => s.kind, status: (s) => s.status, message: (s) => s.message, host: (s) => s.host, container: (s) => s.container }
/** Search conditions, parsed as the hub does: http.route:/cart duration:>500ms -db.system.name:redis, a word is part of the name */
function matcher(text) {
  const tests = (text.match(/(?:"(?:\\.|[^"\\])*"|[^\s"])+/g) ?? []).map((word) => {
    const not = word.length > 1 && word[0] === '-'
    const w = not ? word.slice(1) : word
    const m = /^("[^"]*"|[^\s:="/]+)[:=](?!\/\/)(>=|<=|>|<|=)?(.*)$/.exec(w)
    const plain = (s) => s.replace(/^"|"$/g, '').replace(/\\(["\\])/g, '$1')
    if (!m) return (s) => normalize(s.name).includes(normalize(plain(w))) === !not
    const [field, value] = [plain(m[1]), plain(m[3])]
    if (!value) return () => true
    const of = (s) => (FIELDS[field] ? FIELDS[field](s) : [...s.attrs, ...s.resource].find(([k]) => k === field)?.[1])
    if (COMPARE[m[2]]) {
      const [, n, unit] = /^([\d.]+)([a-zµ]*)$/.exec(value) ?? []
      const want = Number(n) * (unit ? (TIME[unit] ?? NaN) : 1)
      return (s) => COMPARE[m[2]](Number(of(s) || NaN), want) === !not
    }
    return (s) => {
      const got = of(s)
      const fits = !!got && (value === '*' || (value.endsWith('*') ? String(got).startsWith(value.slice(0, -1)) : String(got) === value))
      return fits === !not
    }
  })
  return (s) => tests.every((fits) => fits(s))
}

const quantile = (sorted, q) => sorted[Math.min(sorted.length - 1, Math.floor(sorted.length * q))]
const bandOf = (ns) => Math.max(0, Math.min(64, Math.floor(2 * Math.log2(Math.max(1, ns / 1000)))))
const BANDS = Array.from({ length: 65 }, (_, b) => (b ? 2 ** (b / 2) / 1000 : 0))

export function useTraces({ choice, asked }) {
  const tel = useTelemetry()
  const end = computed(() => tel.state.anchor.getTime())
  const start = computed(() => end.value - (PERIOD_MIN[tel.state.period] ?? 360) * 60_000)
  const selection = computed(() => clipWindow(asked(), start.value, end.value))
  const all = computed(() => (tracesOn.value ? tracesBetween(start.value, end.value) : []))

  const fits = computed(() => {
    const c = choice()
    const text = matcher(c.query)
    return {
      span: (s, { skip = '', length = true } = {}) =>
        (c.all || isEntry(s)) && (skip || !c.service.size || c.service.has(s.service)) && (skip || !c.name || s.name === c.name) && (skip || !c.status || (s.status === 'error') === (c.status === 'error')) &&
        (skip || !c.project.size || c.project.has(s.project)) && (!length || ((!c.min || s.took >= c.min * MS) && (!c.max || s.took < c.max * MS))) && text(s),
    }
  })
  const inside = computed(() => {
    const w = selection.value
    return w ? all.value.filter((x) => x.start >= w.from && x.start < w.to) : all.value
  })
  const found = computed(() => {
    const out = []
    for (const x of inside.value) {
      let best = null
      for (const s of x.spans) if ((!best || s.took > best.took) && fits.value.span(s)) best = s
      if (best) out.push({ x, best })
    }
    return choice().order === 'slow' ? out.sort((a, b) => b.best.took - a.best.took) : out
  })
  const limit = ref(PAGE)
  const hitOf = ({ x, best }) => ({ id: x.id, start: x.start, took: x.took, spans: x.spans.length, errors: x.errors, root: refOf(x, x.spans[0]), found: refOf(x, best), services: x.services })

  return {
    selection, start, end,
    ready: ref(true), failed: ref(''), notes: ref([]),
    reach: () => {},
    period: computed(() => tel.PERIODS.find((p) => p.key === tel.state.period).label),
    heat: computed(() => {
      const stepMs = (end.value - start.value) / BUCKETS
      const cells = new Map()
      let [spans, errors] = [0, 0]
      for (const x of all.value) {
        for (const s of x.spans) {
          if (!fits.value.span(s, { length: false })) continue
          const key = Math.min(BUCKETS - 1, Math.floor((x.start + s.offset / MS - start.value) / stepMs)) * 100 + bandOf(s.took)
          const was = cells.get(key) ?? [0, 0]
          const bad = s.status === 'error' ? 1 : 0
          cells.set(key, [was[0] + 1, was[1] + bad])
          spans++
          errors += bad
        }
      }
      return { from: start.value, stepMs, bands: BANDS, spans, errors, cells: [...cells].map(([k, [n, bad]]) => [Math.floor(k / 100), k % 100, n, bad]) }
    }),
    operations: computed(() => {
      const map = new Map()
      for (const x of inside.value) {
        for (const s of x.spans) {
          if (!fits.value.span(s, { skip: 'facets' })) continue
          const key = `${s.service}\n${s.name}\n${s.kind}`
          if (!map.has(key)) map.set(key, { project: s.project, service: s.service, name: s.name, kind: s.kind, errors: 0, took: [] })
          const o = map.get(key)
          o.took.push(s.took)
          if (s.status === 'error') o.errors++
        }
      }
      return [...map.values()].map(({ took, ...o }) => {
        took.sort((a, b) => a - b)
        return { ...o, count: took.length, p50Ns: quantile(took, 0.5), p95Ns: quantile(took, 0.95) }
      }).sort((a, b) => b.count - a.count)
    }),
    items: computed(() => found.value.slice(0, limit.value).map(hitOf)),
    more: computed(() => (choice().order === 'new' && found.value.length > limit.value ? () => (limit.value += PAGE) : null)),
    projects: computed(() => PROJECTS.map((p) => ({ value: p.id, label: p.name }))),
  }
}

/** Log lines of this request, from the same demo logs as in the "Logs" section */
function linesOf(M, x) {
  const match = (l) => l.attrs?.some(([k, v]) => k === 'trace_id' && v === x.id)
  const around = 60_000
  const sources = LOG_SOURCES.filter((s) => x.services.some((y) => y.service === s.name) && s.type === 'service')
  return scanLogs(M, { sources, levelMask: [1, 1, 1, 1], match, hist: false, from: x.start - around, to: x.start + x.took / MS + around, limit: 200 }).lines.reverse()
}

export function useTrace(id) {
  const tel = useTelemetry()
  const found = computed(() => (tracesOn.value ? traceById(id()) : null))
  return {
    state: computed(() => (found.value ? 'ready' : 'missing')),
    failed: ref(t('traces.one.missingText')),
    trace: computed(() => found.value && { ...found.value, cut: false, notes: [], spans: found.value.spans.map((s) => ({ ...s, ...refOf(found.value, s) })) }),
    lines: computed(() => (found.value ? linesOf(logMatrix(tel), found.value) : [])),
    reload: () => {},
    serviceTo: (s) => {
      const own = EXTRA_SERVICES.find((x) => x.name === s.service)
      return own ? `/services/${own.id}` : null
    },
  }
}
