import { computed, ref } from 'vue'
import { amountKey, byAmount } from '@/data/amountMock'
import { sleep } from '@/lib/time'

// Push in the demo: there is no hub, so the device list is kept in the browser and messages go nowhere
const KEY = amountKey('kazami:push:v1')
const DAY = 86400000

const read = () => JSON.parse(localStorage.getItem(KEY) ?? 'null') ?? byAmount([{ id: 'phone', device: 'Safari · iPhone', createdAt: Date.now() - 20 * DAY, lastAt: Date.now() - DAY, lastError: '' }], { min: [], empty: [] })

export function usePush() {
  const devices = ref(read())
  const save = (list) => {
    devices.value = list
    localStorage.setItem(KEY, JSON.stringify(list))
  }
  return {
    devices,
    here: computed(() => devices.value.find((d) => d.id === 'here')),
    problem: ref(''),
    load: async () => {},
    enable: async () => save([...devices.value, { id: 'here', device: 'Chrome · Windows', createdAt: Date.now(), lastAt: null, lastError: '' }]),
    remove: async (id) => save(devices.value.filter((d) => d.id !== id)),
    async test(id) {
      await sleep(600)
      save(devices.value.map((d) => (d.id === id ? { ...d, lastAt: Date.now() } : d)))
      return ''
    },
  }
}
