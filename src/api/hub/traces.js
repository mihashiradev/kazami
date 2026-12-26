// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { projectOf } from './fleet'
import { lineOf } from './logs'
import { useProjects } from './projects'
import { serviceList } from './serviceList'
import { RANGES, useTimeRange } from '@/composables/useTimeRange'
import { clipWindow } from '@/lib/logFields'
import { stamp } from '@/lib/time'
import { BUCKETS } from '@/lib/traces'
import { t } from '@/i18n'

// Hub traces: search, duration map, operations and a single whole trace
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const time = useTimeRange()
const { projects } = useProjects()
const iso = (ms) => new Date(ms).toISOString()
const NONE = '-' // data without a project

/** The hub accepts traces: the section can be turned off for the whole hub */
export const tracesOn = computed(() => auth.org.value?.traces !== false)

const NOTES = {
  projectUnavailable: (detail) => t('metrics.warn.projectUnavailable', { name: detail }),
  diskFull: () => t('traces.page.diskFull'),
}
const notesOf = (list) => [...new Set(list.map((w) => NOTES[w.code]?.(w.detail) ?? w.code))]

const refOf = (s) => s && { ...s, start: Date.parse(s.start), took: s.durationNs, project: s.project ? projectOf(s.project) : null }
const hitOf = (x) => ({ id: x.id, start: Date.parse(x.start), took: x.durationNs, spans: x.spans, errors: x.errors, root: refOf(x.root), found: refOf(x.found), services: x.services.map((s) => ({ service: s.service, own: s.ownNs })) })

/**
 * Trace list. choice is a function with the page filters: { service, project — Set, name, status, query, min, max (ms), all, order };
 * asked is the window from the address
 */
export function useTraces({ choice, asked }) {
  const period = computed(() => {
    const custom = time.state.key === 'custom'
    const span = custom ? time.state.to - time.state.from : (RANGES.find((r) => r.key === time.state.key) ?? RANGES[0]).span
    const end = custom ? time.state.to : (Math.floor(time.state.now / (span / BUCKETS)) + 1) * (span / BUCKETS)
    return { start: end - span, end }
  })
  const selection = computed(() => clipWindow(asked(), period.value.start, period.value.end))
  const filters = computed(() => {
    const c = choice()
    return { query: c.query.trim() || undefined, service: c.service.size ? [...c.service] : undefined, project: c.project.size ? [...c.project] : undefined, name: c.name || undefined, status: c.status || undefined, all: c.all || undefined }
  })
  const length = computed(() => ({ minMs: choice().min || undefined, maxMs: choice().max || undefined }))
  const order = computed(() => choice().order)

  const ready = ref(false)
  const failed = ref('')
  const page = shallowRef(/** @type {{ items: ReturnType<typeof hitOf>[], next: string | null, notes: string[] }} */ ({ items: [], next: null, notes: [] }))
  const heat = shallowRef(/** @type {any} */ (null))
  const operations = shallowRef(/** @type {any[]} */ ([]))
  const busy = ref(false)
  let stop = new AbortController()
  let shown = ''

  /** @type {(path: any, body: any, signal: AbortSignal) => Promise<any>} */
  const ask = (path, body, signal) => api('post', path, { params: { org: org() }, body, signal })
  const window = () => ({ from: iso(selection.value?.from ?? period.value.start), to: iso((selection.value?.to ?? period.value.end) - 1) })

  async function load() {
    stop.abort()
    const { signal } = (stop = new AbortController())
    if (!org()) return
    const wanted = JSON.stringify([filters.value, length.value, order.value, selection.value, time.state.key, time.state.from, time.state.to])
    const body = { ...filters.value, ...length.value, ...window() }
    const whole = { from: iso(period.value.start), to: iso(period.value.end - 1) }
    const fail = (e) => {
      if (signal.aborted) return
      failed.value = e.text ?? String(e)
      ready.value = true
    }
    failed.value = ''
    await Promise.all([
      ask('/orgs/{org}/traces/search', { ...body, order: order.value }, signal).then((found) => {
        if (signal.aborted) return
        const fresh = found.traces.map(hitOf)
        const old = page.value
        // A timed refresh does not discard older pages already loaded
        const joint = wanted === shown && found.next && order.value === 'new' ? old.items.findIndex((x) => x.id === fresh.at(-1)?.id) : -1
        page.value = { items: joint >= 0 ? [...fresh, ...old.items.slice(joint + 1)] : fresh, next: joint >= 0 ? old.next : found.next, notes: notesOf(found.warnings) }
        shown = wanted
        ready.value = true
      }, fail),
      ask('/orgs/{org}/traces/histogram', { ...filters.value, ...whole, buckets: BUCKETS }, signal).then((h) => !signal.aborted && (heat.value = { ...h, from: Date.parse(h.from) }), fail),
      // Counters of the lists on the left: what else can be selected in this window
      ask('/orgs/{org}/traces/operations', { ...length.value, ...window(), query: filters.value.query, all: filters.value.all }, signal).then((o) => !signal.aborted && (operations.value = o.items), fail),
    ])
  }
  async function more() {
    const { next } = page.value
    if (!next || busy.value) return
    busy.value = true
    const { signal } = stop
    try {
      const found = await ask('/orgs/{org}/traces/search', { ...filters.value, ...length.value, ...window(), order: 'new', before: next }, signal)
      if (signal.aborted) return
      const known = new Set(page.value.items.map((x) => x.id))
      page.value = { ...page.value, items: [...page.value.items, ...found.traces.map(hitOf).filter((x) => !known.has(x.id))], next: found.next }
    } catch (e) {
      if (!signal.aborted) failed.value = e.text ?? String(e)
    } finally {
      busy.value = false
    }
  }
  // The link may have come with a window outside the current period — then show the period around it
  function reach({ from, to }) {
    if (!from || !to || (from >= period.value.start && to <= period.value.end)) return
    const pad = Math.max(to - from, 60_000) * 2
    time.setCustom(from - pad, Math.max(to, Math.min(to + pad, Date.now())))
  }
  watch([filters, length, order, selection, period, org].map((x) => () => JSON.stringify(typeof x === 'function' ? x() : x.value)), load, { immediate: true })
  onScopeDispose(() => stop.abort())

  return {
    selection, ready, failed, heat, operations, reach,
    start: computed(() => period.value.start),
    end: computed(() => period.value.end),
    period: computed(() => (time.state.key === 'custom' ? `${stamp(time.state.from)} — ${stamp(time.state.to)}` : (RANGES.find((r) => r.key === time.state.key) ?? RANGES[0]).label)),
    notes: computed(() => page.value.notes),
    items: computed(() => page.value.items),
    more: computed(() => (page.value.next ? more : null)),
    projects: computed(() => [...projects.value.map((p) => ({ value: p.id, label: p.name })), { value: NONE, label: t('sources.tokens.noProject') }]),
  }
}

const pairs = (o) => Object.entries(o ?? {}).sort(([a], [b]) => a.localeCompare(b, 'en'))
const spanOf = (s) => ({
  ...refOf(s), offset: s.offsetNs, own: s.ownNs, attrs: pairs(s.attrs), resource: pairs(s.resource),
  events: s.events.map((e) => ({ name: e.name, offset: e.offsetNs, attrs: pairs(e.attrs) })), links: s.links.map((l) => ({ ...l, attrs: pairs(l.attrs) })),
})

const LINES = 200
/** A single trace: spans in tree order and log lines of this request */
export function useTrace(id) {
  const state = ref(/** @type {'loading' | 'ready' | 'missing' | 'failed'} */ ('loading'))
  const failed = ref('')
  const trace = shallowRef(/** @type {any} */ (null))
  const lines = shallowRef(/** @type {ReturnType<typeof lineOf>[] | null} */ (null))
  let stop = new AbortController()

  async function load() {
    stop.abort()
    const { signal } = (stop = new AbortController())
    if (!org()) return
    state.value = 'loading'
    trace.value = lines.value = null
    try {
      const x = await api('get', '/orgs/{org}/traces/{trace}', { params: { org: org(), trace: id() }, signal })
      if (signal.aborted) return
      trace.value = { id: x.id, start: Date.parse(x.start), took: x.durationNs, errors: x.errors, cut: x.cut, notes: notesOf(x.warnings), services: x.services.map((s) => ({ service: s.service, own: s.ownNs })), spans: x.spans.map(spanOf) }
      state.value = 'ready'
    } catch (e) {
      if (signal.aborted) return
      failed.value = e.text ?? String(e)
      state.value = e.code === 'trace_not_found' ? 'missing' : 'failed'
      return
    }
    const { start, took } = trace.value
    const around = 60_000 // machine clocks differ slightly
    try {
      const found = await api('post', '/orgs/{org}/logs/search', { params: { org: org() }, body: { query: `trace_id:=${trace.value.id}`, from: iso(start - around), to: iso(start + took / 1e6 + around), limit: LINES }, signal })
      if (!signal.aborted) lines.value = found.lines.map(lineOf).reverse()
    } catch {
      if (!signal.aborted) lines.value = [] // the person may not be allowed to see logs: then there are none
    }
  }
  watch([id, org], load, { immediate: true })
  onScopeDispose(() => stop.abort())
  serviceList.use?.()

  return {
    state, failed, trace, lines, reload: load,
    /** The page of the service with this name, if the hub knows it */
    serviceTo: (s) => {
      const found = serviceList.items.value.filter((x) => x.sources.some((y) => y.service === s.service) && (x.project ?? '') === (s.project?.id ?? ''))
      return found.length === 1 ? `/services/${encodeURIComponent(found[0].id)}` : null
    },
  }
}
