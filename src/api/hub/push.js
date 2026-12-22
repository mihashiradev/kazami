// @ts-check
import { computed, ref } from 'vue'
import { api } from '../client'
import { endpointHash, pushProblem, subscribe, subscription } from '@/lib/push'

// Personal notifications to a phone and browser. Each browser has its own subscription: turn them on
// where they should arrive.
export function usePush() {
  const devices = ref(/** @type {any[]} */ ([]))
  const hash = ref('')
  const problem = ref(pushProblem())
  let key = ''

  async function load() {
    const sub = await subscription().catch(() => null)
    const [state, mine] = await Promise.all([api('get', '/me/push'), sub ? endpointHash(sub.endpoint) : ''])
    key = state.key
    devices.value = state.devices.map((d) => ({ ...d, lastAt: d.lastAt && Date.parse(d.lastAt) }))
    hash.value = mine
  }
  const here = computed(() => devices.value.find((d) => d.hash === hash.value))
  async function remove(id) {
    if (id === here.value?.id) await (await subscription())?.unsubscribe()
    await api('delete', '/me/push/{id}', { params: { id } })
    await load()
  }
  return {
    devices,
    /** This browser in the list of devices */
    here,
    /** Why it cannot be turned on here: see pushProblem */
    problem,
    load,
    async enable() {
      try {
        const { endpoint, keys } = (await subscribe(key)).toJSON()
        await api('post', '/me/push', { body: /** @type {any} */ ({ endpoint, keys }) })
      } finally {
        problem.value = pushProblem()
      }
      await load()
    },
    remove,
    /** Test message: an empty string or the error text */
    async test(id) {
      const { ok, error } = await api('post', '/me/push/{id}/test', { params: { id } })
      await load()
      return ok ? '' : error
    },
  }
}

/**
 * After sign-in, binds the browser subscription to the new session. If the hub does not know this browser
 * for the person — another one signed in or the device was disconnected — the subscription is no longer needed.
 */
export async function renewPush() {
  const sub = await subscription()
  if (!sub) return
  const [{ devices }, hash] = await Promise.all([api('get', '/me/push'), endpointHash(sub.endpoint)])
  if (!devices.some((d) => d.hash === hash)) return void (await sub.unsubscribe())
  const { endpoint, keys } = sub.toJSON()
  await api('post', '/me/push', { body: /** @type {any} */ ({ endpoint, keys }) })
}

/** On sign-out: someone else's alerts must not reach whoever signs in next */
export const dropPush = async () => void (await (await subscription())?.unsubscribe())
