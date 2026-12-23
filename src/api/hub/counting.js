// @ts-check
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { projectOf } from './fleet'
import { splitSteps } from '@/lib/logSteps'
import { utcOffset } from '@/lib/time'
import { t } from '@/i18n'

// Counts read logs from disk and can take long, so we ask for them sparingly
const REST = 10 // a timed count takes no more than a tenth of the time
const WARNINGS = { projectUnavailable: (detail) => t('metrics.warn.projectUnavailable', { name: detail }) }

/** Project name in a count; '' and '-' — data without a project */
export const countedProject = (id) => projectOf(id === '-' ? '' : id).name

/** The hub response in the shape that the screens understand */
export async function askCount(org, choice, from, to, signal) {
  const found = await api('post', '/orgs/{org}/logs/stats', { params: { org }, body: { ...choice, from, to, utcOffset: utcOffset() }, signal })
  const start = Date.parse(found.from)
  return {
    ...found,
    to,
    times: found.stepMs ? (found.groups[0]?.values[0] ?? []).map((_, i) => start + i * found.stepMs) : [],
    warnings: found.warnings.map((w) => WARNINGS[w.code]?.(w.detail) ?? w.code),
  }
}

/**
 * The answer to a question repeated on a timer. While the question is the same (same), a running count
 * is not interrupted, and a finished one repeats only after a rest.
 * @param {() => { same: any, at?: any } | null} question null — nothing to count
 * @param {(q: any, signal: AbortSignal, isNew: boolean) => Promise<any>} ask
 * @param {{ typing?: number, least?: number }} [pace] typing — how long to wait for typing to finish; least — how often to repeat at most
 */
export function useCounting(question, ask, { typing = 0, least = 0 } = {}) {
  const answer = shallowRef(/** @type {any} */ (null))
  const failed = ref('')
  const busy = ref(false)
  let stop = new AbortController()
  let timer
  let running = ''
  let asked = ''
  let restUntil = 0

  function load(now = false) {
    const q = question()
    const mine = q ? JSON.stringify(q.same) : ''
    if (mine && (mine === running || (mine === asked && Date.now() < restUntil))) return
    clearTimeout(timer)
    stop.abort()
    running = ''
    busy.value = !!mine
    if (!mine) {
      answer.value = null
      failed.value = ''
      asked = ''
      return
    }
    if (typing && asked && mine !== asked && !now) timer = setTimeout(() => load(true), typing)
    else run(q, mine)
  }
  async function run(q, mine) {
    const { signal } = (stop = new AbortController())
    const started = Date.now()
    running = mine
    try {
      const found = await ask(q, signal, mine !== asked)
      if (signal.aborted) return
      answer.value = found
      failed.value = ''
    } catch (e) {
      if (signal.aborted) return
      answer.value = null
      failed.value = e.text ?? String(e)
    }
    asked = mine
    running = ''
    restUntil = Date.now() + Math.max(least, (Date.now() - started) * REST)
    busy.value = false
  }
  watch(() => JSON.stringify(question()), () => load(), { immediate: true })
  onScopeDispose(() => {
    clearTimeout(timer)
    stop.abort()
  })
  return {
    answer, failed, busy,
    reload() {
      asked = ''
      running = ''
      load()
    },
  }
}

const DAY = 86_400_000
/** Fields present in the lines matching the choice() conditions; null — not needed yet */
export function useFields(org, choice) {
  const { answer } = useCounting(
    () => {
      const c = org() && choice()
      return c ? { same: [org(), { ...c, query: splitSteps(c.query ?? '').search }] } : null
    },
    async ({ same: [slug, body] }, signal) => {
      const now = Date.now()
      const range = { from: new Date(now - DAY).toISOString(), to: new Date(now).toISOString() }
      // these are hints: without them the field can be typed into the query
      return api('post', '/orgs/{org}/logs/fields', { params: { org: slug }, body: { ...body, ...range }, signal }).then((r) => r.items, () => [])
    },
    { typing: 600 },
  )
  return computed(() => answer.value ?? [])
}
