// @ts-check
import { computed, reactive } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'

// What optional things are already set up: the to-do list on "Overview"
const auth = useAuth()

export function useNextSteps() {
  const on = reactive(/** @type {Record<string, boolean>} */ ({}))
  const org = auth.org.value?.slug ?? ''
  const read = (id, answer) => answer.then((v) => (on[id] = v), () => {}) // not found out — do not show
  return {
    /** { task: done }; tasks that nothing is known about are not here */
    on,
    canEdit: computed(() => auth.allowed('org', 'write')),
    load() {
      const params = { org }
      on.ai = !!auth.org.value?.ai
      return Promise.all([
        auth.allowed('notifications') && read('channel', api('get', '/orgs/{org}/channels', { params }).then((r) => r.items.length > 0)),
        read('mail', api('get', '/orgs/{org}/settings/mail', { params }).then((r) => r.enabled)),
        read('sso', api('get', '/orgs/{org}/settings/sso', { params }).then((r) => r.enabled)),
        auth.hubOwner.value && read('backups', api('get', '/instance/backups/settings').then((r) => r.enabled)),
      ])
    },
  }
}
