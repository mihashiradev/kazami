import { computed, ref, shallowRef } from 'vue'
import { METRIC_CATALOG, addLogMetric, dropLogMetric } from '@/data/metricsMock'
import { PROJECTS } from '@/data/mock'
import { labelNames, singleProblem } from '@/lib/logCount'
import { parseSteps, splitSteps } from '@/lib/logSteps'
import { logMatrix } from '@/lib/logStore'
import { t } from '@/i18n'
import { countLines, linesFor } from './logCounts'

// Saved queries and log metrics on demo data: live until reload. The shape is the same as in hub/logResults.js
const ME = 'danil@kazami.local'
let last = 1
const id = () => `q${last++}`
const refused = (field, text) => Object.assign(new Error(text), { text, fields: { [field]: text } })
const writable = computed(() => PROJECTS.map((p) => ({ value: p.id, label: p.name })))

const saved = shallowRef([
  { name: t('logs.demo.errors'), personal: false, project: null, choice: { query: '| count by name', level: ['error'] }, view: 'bars' },
  { name: t('logs.demo.slow'), personal: false, project: null, choice: { query: '| count, p50(rt), p95(rt) by name' }, view: 'table' },
].map((q) => ({ ...q, id: id(), createdBy: ME, updatedAt: new Date().toISOString(), canEdit: true })))

export function useSavedQueries() {
  return {
    list: saved,
    failed: ref(''),
    everyone: ref(true),
    projects: writable,
    async save({ id: old, ...q }) {
      const one = { ...q, project: q.project ?? null, id: old ?? id(), createdBy: ME, updatedAt: new Date().toISOString(), canEdit: true }
      saved.value = [...saved.value.filter((x) => x.id !== old), one].sort((a, b) => a.name.localeCompare(b.name))
    },
    async remove(old) {
      saved.value = saved.value.filter((x) => x.id !== old)
    },
  }
}

// ——— Metrics from logs ———
/** Metric series for the chart period: the demo computes them from existing lines, the hub from new ones */
function seriesOf({ choice, project, type, labels }) {
  const { steps } = splitSteps(choice.query)
  return (tel, T) => {
    const M = logMatrix(tel)
    const lines = linesFor(M, { ...choice, project: [project ?? '-'] }, T.times[0], T.times.at(-1))
    const bins = T.times.map(() => [])
    for (const l of lines) bins[Math.min(bins.length - 1, Math.ceil((l.ts - T.times[0]) / T.stepMs))]?.push(l)
    const all = new Map()
    bins.forEach((list, i) => {
      if (!list.length) return
      for (const g of countLines(list, steps, T.times[0], T.times.at(-1) + 1).groups) {
        const key = JSON.stringify(g.by)
        if (!all.has(key)) all.set(key, { labels: { project: project ?? '', ...Object.fromEntries(labels.map((n, k) => [n, g.by[k]])) }, values: T.times.map(() => (type === 'counter' ? 0 : null)) })
        all.get(key).values[i] = g.values[0][0]
      }
    })
    if (type === 'counter') for (const s of all.values()) for (let i = 1; i < s.values.length; i++) s.values[i] += s.values[i - 1]
    return [...all.values()]
  }
}
function make({ name, project, choice }) {
  const { calls: [call], by } = parseSteps(splitSteps(choice.query).steps)
  const m = { id: id(), name, project: project ?? null, choice, type: ['count', 'sum'].includes(call.fn) ? 'counter' : 'gauge', labels: labelNames(by), full: false, error: '', createdBy: ME, createdAt: new Date().toISOString(), canEdit: true }
  addLogMetric({ name, type: m.type, group: t('metrics.group.logs'), help: choice.query, labels: ['project', ...m.labels] }, seriesOf(m))
  return { ...m, series: 0 }
}
const metrics = shallowRef([make({ name: 'log_request_p95_seconds', project: 'prod', choice: { query: '| p95(rt) by name' } })])

export function useLogMetrics() {
  return {
    list: metrics,
    failed: ref(''),
    projects: writable,
    unbound: ref(true),
    async create(m) {
      const problem = singleProblem(m.choice.query)
      if (problem) throw refused('query', problem)
      if (!/^[a-zA-Z_]\w{0,119}$/.test(m.name)) throw refused('name', t('logs.metric.badName'))
      if (METRIC_CATALOG.some((x) => x.name === m.name)) throw refused('name', t('logs.metric.taken'))
      const one = make(m)
      metrics.value = [...metrics.value, one]
      return one
    },
    async remove(old) {
      dropLogMetric(metrics.value.find((m) => m.id === old).name)
      metrics.value = metrics.value.filter((m) => m.id !== old)
    },
  }
}

export const useLogTargets = () => ({ widget: ref(true), alert: ref(true), metric: ref(true) })
