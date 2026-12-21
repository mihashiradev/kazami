import { onScopeDispose, reactive, shallowRef, watch } from 'vue'
import { useMetrics } from '@backend/metrics'
import { useTimeRange } from '@/composables/useTimeRange'

// Queries of the "Metrics" page: what is written, what has run and what the hub answered.
// All queries are drawn on one chart, so the answers are shown together, for one period.
const TYPING_MS = 700

let seq = 0
const makeQuery = (expr = '', legend = '') => reactive({ id: ++seq, expr, legend, applied: expr, hidden: false, showLegend: !!legend, draft: null })

/** @param {[string, string][]} initial pairs of "query, series label" */
export function useMetricQueries(initial) {
  const metrics = useMetrics()
  const { range } = useTimeRange()
  const queries = reactive(initial.map(([expr, legend]) => makeQuery(expr, legend)))
  // { range, byId: Map(id → { expr, times, stepMs, unit, series, warnings } | { expr, error, pos }) }
  const results = shallowRef({ range: null, byId: new Map() })
  const busy = shallowRef(false)

  // ——— While typing: only a query without errors runs by itself ———
  const timers = new Map()
  function check(q) {
    clearTimeout(timers.get(q.id))
    q.draft = null
    if (q.expr === q.applied) return
    timers.set(
      q.id,
      setTimeout(async () => {
        const { expr } = q
        const wrong = expr.trim() ? await metrics.check(expr) : null
        if (q.expr !== expr) return // more has already been typed
        if (wrong) q.draft = wrong
        else q.applied = expr
      }, TYPING_MS),
    )
  }
  const stops = new Map()
  const track = (q) => stops.set(q.id, watch(() => q.expr, () => check(q), { flush: 'sync' }))
  queries.forEach(track)

  function apply(q) {
    clearTimeout(timers.get(q.id))
    q.draft = null
    q.applied = q.expr
  }

  // ——— Execution ———
  let abort = null
  let running = ''
  let again = false

  async function ask(q, at, signal) {
    const expr = q.applied
    if (!expr.trim()) return { expr, empty: true }
    try {
      return { expr, ...(await metrics.run(expr, at, signal)) }
    } catch (e) {
      if (signal.aborted) throw e
      return { expr, error: e.text ?? e.message, pos: e.position ?? null }
    }
  }

  async function run(force = false) {
    const at = range.value
    const what = JSON.stringify([queries.map((q) => [q.id, q.applied]), at.step, at.to - at.from, at.live || at.id])
    // The same question for a slightly later moment: wait for the answer rather than start over
    if (abort && what === running) return void (again = true)
    abort?.abort()
    const mine = (abort = new AbortController())
    running = what
    again = false
    busy.value = true
    const old = results.value
    try {
      const found = await Promise.all(
        queries.map(async (q) => {
          const last = old.byId.get(q.id)
          const fresh = !force && old.range?.id === at.id && last?.expr === q.applied && !last.error
          return [q.id, fresh ? last : await ask(q, at, mine.signal)]
        }),
      )
      if (!mine.signal.aborted) results.value = { range: at, byId: new Map(found) }
    } catch (e) {
      if (!mine.signal.aborted) throw e
    } finally {
      if (abort === mine) {
        abort = null
        busy.value = false
        if (again) run()
      }
    }
  }
  watch([() => queries.map((q) => `${q.id} ${q.applied}`).join('\n'), () => range.value.id], () => run(), { immediate: true })

  onScopeDispose(() => {
    abort?.abort()
    again = false
    for (const timer of timers.values()) clearTimeout(timer)
  })

  return {
    queries,
    results,
    busy,
    apply,
    rerun: () => run(true),
    add(expr = '') {
      const q = makeQuery(expr)
      queries.push(q)
      track(q)
    },
    remove(i) {
      const [q] = queries.splice(i, 1)
      stops.get(q.id)()
      clearTimeout(timers.get(q.id))
    },
  }
}
