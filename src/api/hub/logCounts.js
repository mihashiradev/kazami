// @ts-check
import { shallowRef } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'
import { askCount, countedProject, useCounting, useFields } from './counting'
import { joinSteps } from '@/lib/logSteps'

export { countedProject }

// Counting over logs: the hub response and the fields that can be counted by
const auth = useAuth()

/** @param {{ query: any, window: any, steps: () => string | null, org: () => string }} page */
export function useCounts({ query, window, steps, org }) {
  const fields = shallowRef(/** @type {{ name: string, from: string, number: boolean, example: string }[]} */ ([]))
  const counting = useCounting(
    () => {
      const { from, to } = window.value
      return steps() && org() ? { same: [org(), query.value, steps(), Date.parse(to) - Date.parse(from)], at: { from, to } } : null
    },
    ({ same: [slug, choice, text], at }, signal, isNew) => {
      if (isNew) {
        api('post', '/orgs/{org}/logs/fields', { params: { org: slug }, body: { ...choice, ...at }, signal }).then(
          ({ items }) => !signal.aborted && (fields.value = items),
          () => {}, // these are hints: without them the field can be typed into the query
        )
      }
      return askCount(slug, { ...choice, query: joinSteps(choice.query ?? '', text) }, at.from, at.to, signal)
    },
  )
  return { ...counting, fields, projectName: countedProject }
}

/** Fields for the builder outside the logs page; choice is a function, null — not needed yet */
export const useLogFields = (choice) => useFields(() => auth.org.value?.slug ?? '', choice)
