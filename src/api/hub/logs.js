// @ts-check
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { projectOf } from './fleet'
import { useCounts } from './logCounts'
import { useProjects } from './projects'
import { RANGES, useTimeRange } from '@/composables/useTimeRange'
import { termMarker } from '@/lib/highlight'
import { BUCKETS, LEVELS, LEVEL_LABEL, TYPES, clipWindow, nameLabel } from '@/lib/logFields'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Hub logs: search, histogram, filter counters, neighboring lines and live stream
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''
const time = useTimeRange()
const rangeOf = (key) => RANGES.find((r) => r.key === key) ?? RANGES[0]
const { projects } = useProjects()

const PAGE = 300
const NONE = '-' // data without a project
const iso = (ms) => new Date(ms).toISOString()

/** A line from the hub response */
export function lineOf(l) {
  const { image, compose, stream, ...rest } = l.attrs
  const link =
    l.type === 'container' ? `/hosts/${encodeURIComponent(l.host)}/containers/${encodeURIComponent(l.name)}` : l.host && l.type !== 'service' ? `/hosts/${encodeURIComponent(l.host)}` : null
  return {
    id: l.id, at: l.time, ts: Date.parse(l.time), level: l.level, msg: l.message,
    src: { type: l.type, name: l.name, host: l.host || null, project: l.project ? projectOf(l.project) : null, projectId: l.project ?? '', image, compose, link },
    attrs: Object.entries({ ...(l.traceId && { trace_id: l.traceId }), ...(l.spanId && { span_id: l.spanId }), ...(stream && { stream }), ...rest }),
  }
}

const NOTES = {
  projectUnavailable: (detail) => t('metrics.warn.projectUnavailable', { name: detail }),
  diskFull: () => t('logs.page.diskFull'),
}

/**
 * Explorer: filters, text and asked (the window from the address) are functions with the current page state.
 * steps are the count steps after |; while there are any, a count comes instead of lines.
 */
export function useLogs({ filters, text, steps, asked }) {
  // The end of the period is on a histogram bar boundary: otherwise the bars would shift on every refresh
  const period = computed(() => {
    const custom = time.state.key === 'custom'
    const span = custom ? time.state.to - time.state.from : rangeOf(time.state.key).span
    const end = custom ? time.state.to : (Math.floor(time.state.now / (span / BUCKETS)) + 1) * (span / BUCKETS)
    return { start: end - span, end }
  })
  const selection = computed(() => clipWindow(asked(), period.value.start, period.value.end))
  const query = computed(() => {
    const f = filters()
    return { query: text().trim() || undefined, ...Object.fromEntries(['level', 'type', 'project', 'host', 'name'].map((d) => [d, f[d].size ? [...f[d]] : undefined])) }
  })
  const window = computed(() => ({ from: iso(selection.value?.from ?? period.value.start), to: iso((selection.value?.to ?? period.value.end) - 1) }))

  const counts = useCounts({ query, window, steps, org })

  const ready = ref(false)
  const failed = ref('')
  const page = shallowRef(/** @type {{ lines: ReturnType<typeof lineOf>[], next: string | null, notes: string[], mark: (text: string) => any[] }} */ ({ lines: [], next: null, notes: [], mark: termMarker([]) }))
  const facetData = shallowRef(/** @type {any} */ (null))
  const hist = shallowRef(Array.from({ length: BUCKETS }, () => [0, 0, 0, 0]))
  const moreBusy = ref(false)

  const params = () => ({ org: org() })
  let stop = new AbortController()
  let shown = '' // the query whose lines are on screen now

  async function load() {
    stop.abort()
    const mine = (stop = new AbortController())
    const { signal } = mine
    const wanted = JSON.stringify([query.value, selection.value, time.state.key, time.state.from, time.state.to])
    const body = { ...query.value, ...window.value }
    const whole = { ...query.value, from: iso(period.value.start), to: iso(period.value.end - 1) }
    if (!org()) return
    /** @type {(path: any, extra: any) => Promise<any>} */
    const ask = (path, extra) => api('post', path, { params: params(), body: extra, signal })
    const fail = (e) => {
      if (signal.aborted) return
      failed.value = e.text ?? String(e)
      shown = ''
      ready.value = true
    }
    failed.value = ''
    // Each part is shown as soon as it arrives: lines are usually faster than counts
    await Promise.all([
      !steps() && ask('/orgs/{org}/logs/search', { ...body, limit: PAGE }).then((found) => {
        if (signal.aborted) return
        const fresh = found.lines.map(lineOf)
        const old = page.value
        // A timed refresh does not discard older pages already loaded
        const joint = wanted === shown && found.next ? old.lines.findIndex((l) => l.at === found.next) : -1
        page.value = {
          lines: joint >= 0 ? [...fresh, ...old.lines.slice(joint)] : fresh,
          next: joint >= 0 ? old.next : found.next,
          notes: found.warnings.map((w) => NOTES[w.code]?.(w.detail) ?? w.code),
          mark: termMarker(found.terms),
        }
        shown = wanted
        ready.value = true
      }, fail),
      ask('/orgs/{org}/logs/facets', body).then((counts) => !signal.aborted && (facetData.value = counts), fail),
      ask('/orgs/{org}/logs/histogram', { ...whole, buckets: BUCKETS }).then((bars) => !signal.aborted && (hist.value = bars.counts), fail),
    ])
  }
  async function more() {
    const { next } = page.value
    if (!next || moreBusy.value) return
    moreBusy.value = true
    const { signal } = stop
    try {
      const found = await api('post', '/orgs/{org}/logs/search', { params: params(), body: { ...query.value, ...window.value, to: next, limit: PAGE }, signal })
      if (!signal.aborted) page.value = { ...page.value, lines: [...page.value.lines, ...found.lines.map(lineOf)], next: found.next }
    } catch (e) {
      if (!signal.aborted) failed.value = e.text ?? String(e)
    } finally {
      moreBusy.value = false
    }
  }

  // The link may have come with a window outside the current period — then show the period around it
  function reach({ from, to }) {
    if (!from || !to || (from >= period.value.start && to <= period.value.end)) return
    const pad = Math.max(to - from, 60_000) * 2
    time.setCustom(from - pad, Math.max(to, Math.min(to + pad, Date.now())))
  }

  watch([query, window, () => org(), () => !steps()], load, { immediate: true })
  onBeforeUnmount(() => stop.abort())

  const facets = computed(() => {
    const f = filters()
    const data = facetData.value
    const of = (dim) => Object.fromEntries((data?.[dim].values ?? []).map((v) => [v.value, v.count]))
    const fixed = (dim, list) => {
      const n = of(dim)
      return list.map((i) => ({ ...i, count: n[i.value] ?? 0, selected: f[dim].has(i.value) }))
    }
    const open = (dim, label = (v) => v) => {
      const list = (data?.[dim].values ?? []).map((v) => ({ value: v.value, label: label(v.value), count: v.count, selected: f[dim].has(v.value) }))
      // The selection is visible even if no lines match the other conditions
      for (const v of f[dim]) if (!list.some((i) => i.value === v)) list.push({ value: v, label: label(v), count: 0, selected: true })
      return list
    }
    const named = projects.value.map((p) => ({ value: p.id, label: p.name }))
    if (of('project')[NONE] || f.project.has(NONE)) named.push({ value: NONE, label: t('sources.tokens.noProject') })
    return [
      { key: 'level', label: t('logs.page.level'), items: fixed('level', LEVELS.map((l) => ({ value: l, label: LEVEL_LABEL[l], swatch: l }))) },
      { key: 'type', label: t('logs.page.sourceType'), items: fixed('type', TYPES.map((x) => ({ value: x.key, label: x.label }))) },
      { key: 'project', label: t('logs.page.project'), items: fixed('project', named) },
      { key: 'host', label: t('logs.page.host'), items: open('host') },
      { key: 'name', label: t('logs.page.name'), items: open('name', nameLabel) },
    ].filter((x) => x.items.length)
  })

  return {
    selection,
    placeholder: t('logs.page.placeholderHub'),
    start: computed(() => period.value.start),
    end: computed(() => period.value.end),
    period: computed(() => (time.state.key === 'custom' ? `${stamp(time.state.from)} — ${stamp(time.state.to)}` : rangeOf(time.state.key).label)),
    subtitle: t('logs.page.subtitleHub'),
    reach,
    counts,
    reload: () => (load(), counts.reload()),
    ready,
    failed,
    notes: computed(() => page.value.notes),
    hist,
    facets,
    lines: computed(() => page.value.lines),
    total: computed(() => facetData.value?.lines ?? 0),
    partial: ref(null),
    /** Load older lines; null — all are shown */
    more: computed(() => (page.value.next ? more : null)),
    highlight: (msg) => page.value.mark(msg),
    /** Neighboring lines of the same source */
    async context(line) {
      const { type, host, name, projectId } = line.src
      const { items } = await api('get', '/orgs/{org}/logs/context', { params: params(), query: { project: projectId, type, host: host ?? '', name, id: line.id, time: line.at } })
      return items.map(lineOf)
    },
  }
}

const KEEP = 1000 // lines in the live stream
const HISTORY_DAYS = 30

/** A container's live stream: the last lines and new ones while active() */
export function useContainerLogs(container, active) {
  const lines = shallowRef(/** @type {ReturnType<typeof lineOf>[]} */ ([]))
  const ready = ref(false)
  const failed = ref('')
  const dropped = ref(0)
  const source = { type: 'container', host: container.host, name: container.name }
  /** @type {EventSource | null} */
  let stream = null
  let timer
  let gone = false

  function add(list) {
    const known = new Set(lines.value.map((l) => l.id))
    const fresh = list.filter((l) => !known.has(l.id))
    if (fresh.length) lines.value = [...lines.value, ...fresh].sort((a, b) => a.ts - b.ts).slice(-KEEP)
  }
  async function history() {
    try {
      const now = Date.now()
      const found = await api('post', '/orgs/{org}/logs/search', {
        params: { org: org() },
        body: { type: ['container'], host: [source.host], name: [source.name], from: iso(now - HISTORY_DAYS * 86_400_000), to: iso(now + 60_000), limit: 500 },
      })
      if (gone) return
      add(found.lines.map(lineOf))
      failed.value = ''
    } catch (e) {
      failed.value = e.text ?? String(e)
    }
    ready.value = true
  }
  function close() {
    stream?.close()
    stream = null
    clearTimeout(timer)
  }
  function sync() {
    if (!active() || document.hidden) return close()
    if (stream && stream.readyState !== EventSource.CLOSED) return
    const query = new URLSearchParams(source)
    stream = new EventSource(`/api/v1/orgs/${org()}/logs/tail?${query}`) // reconnects by itself
    stream.onmessage = (e) => {
      const next = JSON.parse(e.data)
      if (!next.lines.length && !next.dropped) {
        // The stream is (re)opened. Search will see lines written just before this in a second
        history()
        clearTimeout(timer)
        timer = setTimeout(history, 2500)
        return
      }
      dropped.value += next.dropped
      add(next.lines.map(lineOf))
    }
  }
  watch(active, sync)
  document.addEventListener('visibilitychange', sync)
  history()
  sync()
  onBeforeUnmount(() => {
    gone = true
    document.removeEventListener('visibilitychange', sync)
    close()
  })
  return { lines, ready, failed, dropped }
}

