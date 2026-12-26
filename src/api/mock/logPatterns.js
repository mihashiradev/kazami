import { shallowRef } from 'vue'
import { patternProblem, pieces } from '@/lib/logPattern'
import { LOG_SOURCES } from '@/lib/logStore'
import { TYPES } from '@/lib/types'
import { t } from '@/i18n'

// Field patterns on demo data: live until reload. The shape is the same as in hub/logPatterns.js
let last = 1
const make = (p) => ({ id: `p${last++}`, createdBy: 'danil@kazami.local', canEdit: true, ...p, fields: pieces(p.pattern).map((x) => x.name).filter((n) => n && n !== '_') })
// Web servers write plain text: a pattern for them is already made
const web = new Map(LOG_SOURCES.filter((s) => s.kind === 'web').map((s) => [`${s.project?.id} ${s.name}`, { project: s.project?.id ?? null, type: s.type, name: s.name }]))
const files = new Map(LOG_SOURCES.filter((s) => s.kind === 'nginx').map((s) => [s.project?.id, { project: s.project?.id ?? null, type: s.type, name: s.name }]))
export const patterns = shallowRef([
  ...[...web.values()].map((s) => make({ ...s, pattern: '<ip> "<method> <path> HTTP/<_>" <status> <bytes> rt=' })),
  ...[...files.values()].flatMap((s) => TYPES.nginx.logs.patterns.map(({ pattern }) => make({ ...s, pattern }))),
])

export function useLogPatterns() {
  return {
    list: patterns,
    canEdit: () => true,
    async save({ id, project, type, name, pattern }) {
      const wrong = patternProblem(pattern)
      if (wrong) throw Object.assign(new Error(t(`logs.pattern.err.${wrong}`)), { fields: { pattern: t(`logs.pattern.err.${wrong}`) } })
      patterns.value = id ? patterns.value.map((p) => (p.id === id ? make({ ...p, pattern }) : p)) : [...patterns.value, make({ project: project || null, type, name, pattern })]
    },
    async remove(id) {
      patterns.value = patterns.value.filter((p) => p.id !== id)
    },
  }
}
