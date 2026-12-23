import { computed, onBeforeUnmount, ref } from 'vue'
import { PROJECTS } from '@/data/mock'
import { useTelemetry } from '@/composables/useTelemetry'
import { highlightParts } from '@/lib/highlight'
import { LEVELS, LEVEL_LABEL, TYPES, clipWindow, nameLabel } from '@/lib/logFields'
import { LOG_SOURCES, contextOf, histogram, logMatrix, scanLogs, totalsBySource } from '@/lib/logStore'
import { isStreaming, logHistory, nextLog } from '@/lib/logs'
import { t } from '@/i18n'
import { searchOf, useCounts } from './logCounts'
import { patterns } from './logPatterns'

// Logs on demo data. The shape is the same as in hub/logs.js
const SRC_VALUE = {
  type: (s) => s.type,
  project: (s) => s.project?.id ?? '',
  host: (s) => s.host ?? '',
  name: (s) => s.name,
}
const LIMIT = 1000
const BUDGET = 100_000 // lines per scan

/** Explorer: filters, text and asked (the window from the address) are functions with the current page state */
export function useLogs({ filters, text, steps, asked }) {
  const tel = useTelemetry()
  const M = computed(() => {
    void tel.state.anchor
    return logMatrix(tel)
  })
  const selection = computed(() => clipWindow(asked(), M.value.start, M.value.end))
  const from = computed(() => selection.value?.from ?? M.value.start)
  const to = computed(() => selection.value?.to ?? M.value.end)
  const search = computed(() => {
    void patterns.value
    return searchOf(text())
  })
  const levelMask = computed(() => LEVELS.map((l) => !filters().level.size || filters().level.has(l)))

  function passes(src, skip) {
    return Object.keys(SRC_VALUE).every((d) => d === skip || !filters()[d].size || filters()[d].has(SRC_VALUE[d](src)))
  }
  const sources = computed(() => LOG_SOURCES.filter((s) => passes(s)))
  const totals = computed(() => totalsBySource(M.value, from.value, to.value))
  const masked = (idx) => totals.value[idx].reduce((n, v, l) => n + (levelMask.value[l] ? v : 0), 0)

  const result = computed(() =>
    scanLogs(M.value, { sources: sources.value, levelMask: levelMask.value, match: search.value.match, from: from.value, to: to.value, limit: LIMIT, budget: BUDGET }),
  )
  const searching = computed(() => !!search.value.match)
  // Counting needs all lines of the window, not only the shown ones
  const all = computed(() => scanLogs(M.value, { sources: sources.value, levelMask: levelMask.value, match: search.value.match, hist: false, from: from.value, to: to.value, limit: Infinity, budget: BUDGET }))
  const counts = useCounts({ lines: () => all.value.lines, steps, from, to })

  function countBy(dim, keyOf) {
    const out = new Map()
    for (const s of LOG_SOURCES) {
      const k = passes(s, dim) ? keyOf(s) : ''
      if (k !== '') out.set(k, (out.get(k) ?? 0) + masked(s.idx))
    }
    return out
  }
  const facets = computed(() => {
    const f = filters()
    const levelCounts = [0, 0, 0, 0]
    for (const s of sources.value) totals.value[s.idx].forEach((v, l) => (levelCounts[l] += v))
    const byCount = (a, b) => b.count - a.count || a.label.localeCompare(b.label, 'en', { numeric: true })
    const items = (dim, map, label = (v) => v) =>
      [...map.entries()]
        .map(([value, count]) => ({ value, label: label(value), count, selected: f[dim].has(value) }))
        .filter((i) => i.count || i.selected)
        .sort(byCount)
    const types = countBy('type', SRC_VALUE.type)
    const projects = countBy('project', SRC_VALUE.project)
    return [
      { key: 'level', label: t('logs.page.level'), items: LEVELS.map((l, k) => ({ value: l, label: LEVEL_LABEL[l], count: levelCounts[k], swatch: l, selected: f.level.has(l) })) },
      { key: 'type', label: t('logs.page.sourceType'), items: TYPES.map((tp) => ({ value: tp.key, label: tp.label, count: types.get(tp.key) ?? 0, selected: f.type.has(tp.key) })) },
      { key: 'project', label: t('logs.page.project'), items: PROJECTS.map((p) => ({ value: p.id, label: p.name, count: projects.get(p.id) ?? 0, selected: f.project.has(p.id) })) },
      { key: 'host', label: t('logs.page.host'), items: items('host', countBy('host', SRC_VALUE.host)) },
      { key: 'name', label: t('logs.page.name'), items: items('name', countBy('name', SRC_VALUE.name), nameLabel) },
    ]
  })

  return {
    selection,
    placeholder: t('logs.page.placeholder'),
    start: computed(() => M.value.start),
    end: computed(() => M.value.end),
    period: computed(() => tel.PERIODS.find((p) => p.key === tel.state.period).label),
    subtitle: t('logs.page.subtitle', { sources: t('logs.page.sources', LOG_SOURCES.length) }),
    counts,
    reload: () => {},
    ready: ref(true),
    failed: ref(''),
    notes: ref([]),
    hist: computed(() => (searching.value ? result.value.hist : histogram(M.value, sources.value, levelMask.value))),
    facets,
    lines: computed(() => result.value.lines),
    total: computed(() => (searching.value ? result.value.matched : sources.value.reduce((n, s) => n + masked(s.idx), 0))),
    /** How many lines were scanned, if the search stopped there, and from what time */
    partial: computed(() => {
      const seen = steps() ? all.value : searching.value ? result.value : null
      return seen && !seen.complete ? { scanned: seen.scanned, from: seen.oldest } : null
    }),
    more: ref(null),
    highlight: (msg) => highlightParts(msg, search.value.tokens),
    // For a line from a link only the source number is known
    context: async (line) => {
      const src = line.src.idx == null ? LOG_SOURCES[Number(line.id.split(':')[0])] : line.src
      return src ? contextOf(M.value, { ...line, src }) : []
    },
  }
}

/** Live container stream: history and new lines while active() */
export function useContainerLogs(container, active) {
  const MAX = 600
  const wrap = (l) => ({ ...l, ts: +l.ts })
  const lines = ref(logHistory(container).map(wrap))
  let timer
  const schedule = () => {
    timer = setTimeout(() => {
      if (active() && isStreaming(container) && !document.hidden) lines.value = [...lines.value.slice(-(MAX - 1)), wrap(nextLog(container))]
      schedule()
    }, 700 + Math.random() * 1600)
  }
  schedule()
  onBeforeUnmount(() => clearTimeout(timer))
  return { lines, ready: ref(true), failed: ref(''), dropped: ref(0) }
}
