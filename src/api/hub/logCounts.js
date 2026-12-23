// @ts-check
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { api } from '../client'
import { projectOf } from './fleet'
import { joinSteps } from '@/lib/logSteps'
import { utcOffset } from '@/lib/time'
import { t } from '@/i18n'

// Counting over logs: the hub response and the fields that can be counted by
const WARNINGS = { projectUnavailable: (detail) => t('metrics.warn.projectUnavailable', { name: detail }) }
const REST = 10 // a timed count takes no more than a tenth of the time

/** @param {{ query: any, window: any, steps: () => string | null, org: () => string }} page */
export function useCounts({ query, window, steps, org }) {
  const answer = shallowRef(/** @type {any} */ (null))
  const failed = ref('')
  const busy = ref(false)
  const fields = shallowRef(/** @type {{ name: string, from: string, number: boolean, example: string }[]} */ ([]))

  let stop = new AbortController()
  let running = ''
  let restUntil = 0
  let asked = ''

  const question = () => JSON.stringify([org(), query.value, steps(), Date.parse(window.value.to) - Date.parse(window.value.from)])

  async function load() {
    const mine = question()
    // The same question for a slightly later moment: do not interrupt a running count, do not repeat a long one too often
    if (mine === running || (mine === asked && Date.now() < restUntil)) return
    stop.abort()
    running = ''
    if (!steps() || !org()) return
    const { signal } = (stop = new AbortController())
    running = mine
    busy.value = true
    if (mine !== asked) loadFields(signal)
    const started = Date.now()
    try {
      const body = { ...query.value, ...window.value, query: joinSteps(query.value.query, steps()), utcOffset: utcOffset() }
      const found = await api('post', '/orgs/{org}/logs/stats', { params: { org: org() }, body, signal })
      if (signal.aborted) return
      const from = Date.parse(found.from)
      answer.value = {
        ...found,
        times: found.stepMs ? (found.groups[0]?.values[0] ?? []).map((_, i) => from + i * found.stepMs) : [],
        warnings: found.warnings.map((w) => WARNINGS[w.code]?.(w.detail) ?? w.code),
      }
      failed.value = ''
    } catch (e) {
      if (signal.aborted) return
      failed.value = e.text ?? String(e)
      answer.value = null
    }
    asked = mine
    running = ''
    restUntil = Date.now() + (Date.now() - started) * REST
    busy.value = false
  }
  async function loadFields(signal) {
    try {
      const { items } = await api('post', '/orgs/{org}/logs/fields', { params: { org: org() }, body: { ...query.value, ...window.value }, signal })
      if (!signal.aborted) fields.value = items
    } catch {
      // these are hints: without them the field can be typed into the query
    }
  }

  watch([query, window, steps, org], load, { immediate: true })
  onBeforeUnmount(() => stop.abort())

  return {
    answer: computed(() => (steps() ? answer.value : null)),
    failed: computed(() => (steps() ? failed.value : '')),
    busy,
    fields,
    projectName: (id) => projectOf(id === '-' ? '' : id).name,
    reload() {
      asked = ''
      stop.abort()
      running = ''
      load()
    },
  }
}
