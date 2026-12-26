// @ts-check
import { computed } from 'vue'
import { api } from '../client'
import { useAuth } from './auth'

const auth = useAuth()

/** What the menu shows, services or containers: one for the whole organization, changed in "Settings → General" */
export const workloads = computed(() => auth.org.value?.workloads ?? 'services')
export async function setWorkloads(v) {
  const params = { org: auth.org.value?.slug ?? '' }
  const { version } = await api('get', '/orgs/{org}', { params })
  await api('patch', '/orgs/{org}', { params, body: { workloads: v }, version })
  await auth.reload()
}
