// @ts-check
import { computed } from 'vue'
import { api } from '../client'
import { mayAnywhere, mayIn } from './alertList'
import { useAuth } from './auth'
import { useList } from './list'
import { useProjects } from './projects'

// What remains of a log query: saved queries and metrics that the hub counts over new lines
const auth = useAuth()
const { projects } = useProjects()
const org = () => auth.org.value?.slug ?? ''
const reads = () => mayAnywhere('telemetry', 'read')

const saved = useList([], async (slug) => (reads() ? (await api('get', '/orgs/{org}/logs/queries', { params: { org: slug } })).items : []))
const metrics = useList([], async (slug) => (reads() ? (await api('get', '/orgs/{org}/logs/metrics', { params: { org: slug } })).items : []))

const writable = computed(() => projects.value.filter((p) => mayIn('telemetry', p.id, 'write')).map((p) => ({ value: p.id, label: p.name })))

export function useSavedQueries() {
  saved.use()
  return {
    list: saved.items,
    failed: saved.failed,
    /** Who it can be shared with: null — the whole organization */
    everyone: computed(() => mayIn('telemetry', null, 'write')),
    projects: writable,
    /** A new query or, if there is an id, a replacement of the old one */
    async save({ id, name, personal, project, choice, view }) {
      const body = { name, personal, project: project ?? null, choice, view }
      if (id) await api('put', '/orgs/{org}/logs/queries/{id}', { params: { org: org(), id }, body })
      else await api('post', '/orgs/{org}/logs/queries', { params: { org: org() }, body })
      await saved.read()
    },
    async remove(id) {
      await api('delete', '/orgs/{org}/logs/queries/{id}', { params: { org: org(), id } })
      await saved.read()
    },
  }
}

export function useLogMetrics() {
  metrics.use()
  return {
    list: metrics.items,
    failed: metrics.failed,
    projects: writable,
    /** Whether lines without a project can be counted too */
    unbound: computed(() => mayIn('telemetry', null, 'write')),
    async create({ name, project, choice }) {
      const made = await api('post', '/orgs/{org}/logs/metrics', { params: { org: org() }, body: { name, project: project ?? null, choice } })
      await metrics.read()
      return made
    },
    async remove(id) {
      await api('delete', '/orgs/{org}/logs/metrics/{id}', { params: { org: org(), id } })
      await metrics.read()
    },
  }
}

/** What can be made from the query */
export const useLogTargets = () => ({
  widget: computed(() => mayAnywhere('dashboards', 'write')),
  alert: computed(() => mayAnywhere('alerts', 'write')),
  metric: computed(() => mayAnywhere('telemetry', 'write')),
})
