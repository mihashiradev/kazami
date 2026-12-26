import { computed, reactive } from 'vue'
import { LOG_FILES, accessMock } from '@/data/hostLogsMock'
import { allowed, covers } from '@/lib/hostLogs'

// Which logs to collect from a host, on demo data: lives until reload. The shape is the same as logSettings in hub/hostPage.js
const chosen = reactive({})
const ASK_MS = 1500 // the agent does not learn about new files right away

const first = (id) => {
  const files = LOG_FILES[id] ?? []
  return { containers: true, system: true, files: files.map(({ path, name }) => ({ path, name })), known: files.map((f) => f.path) }
}

export const useHostLogs = (host) =>
  computed(() => {
    const h = host()
    if (!h) return null
    const now = chosen[h.id] ?? first(h.id)
    const access = accessMock(h)
    const statusOf = ({ path }) => {
      const files = access.found.filter((p) => covers(path, p)).length
      return { path, files, code: allowed(path, access.folders) ? (files ? '' : 'none') : 'forbidden' }
    }
    return {
      containers: now.containers, system: now.system, files: now.files, online: h.online, project: h.project, canEdit: true,
      access: { ...access, status: access.state === 'on' ? now.files.filter((f) => now.known.includes(f.path)).map(statusOf) : [] },
      async save(want) {
        chosen[h.id] = { ...want, known: now.known }
        setTimeout(() => (chosen[h.id].known = want.files.map((f) => f.path)), ASK_MS)
      },
    }
  })
