// @ts-check
import { api } from '../client'
import { mayIn } from './alertList'
import { useAuth } from './auth'
import { useList } from './list'

// Field patterns: how to read the lines of a container or service
const auth = useAuth()
const org = () => auth.org.value?.slug ?? ''

const patterns = useList([], async (slug) => (await api('get', '/orgs/{org}/logs/patterns', { params: { org: slug } })).items)

export function useLogPatterns() {
  patterns.use()
  return {
    list: patterns.items,
    canEdit: (project) => mayIn('telemetry', project || null, 'write'),
    /** A new pattern or, if there is an id, new text */
    async save({ id, project, type, name, pattern }) {
      if (id) await api('put', '/orgs/{org}/logs/patterns/{id}', { params: { org: org(), id }, body: { pattern } })
      else await api('post', '/orgs/{org}/logs/patterns', { params: { org: org() }, body: { project: project || null, type, name, pattern } })
      await patterns.read()
    },
    async remove(id) {
      await api('delete', '/orgs/{org}/logs/patterns/{id}', { params: { org: org(), id } })
      await patterns.read()
    },
  }
}
